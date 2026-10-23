// Package httpapi — REST API сервиса: маршруты, разбор запросов, формат ответов и ошибок.
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/checks"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/ratelimit"
)

// Service — сценарии предметной области, которые нужны HTTP-слою.
type Service interface {
	Check(ctx context.Context, url string) (checks.Check, error)
	Get(ctx context.Context, id uuid.UUID) (checks.Check, error)
	Recent(ctx context.Context, limit int) ([]checks.Check, error)
	Stats(ctx context.Context) (checks.Stats, error)
	ModelInfo(ctx context.Context) (checks.ModelInfo, error)
}

// Probe проверяет готовность зависимости (база данных, ML-сервис).
type Probe func(ctx context.Context) error

// Options — зависимости обработчика. Новая зависимость добавляется полем,
// а новый маршрут — строкой в routes(): остальной код не меняется.
type Options struct {
	Service    Service
	Log        *slog.Logger
	Limiter    *ratelimit.Limiter // nil — без ограничения частоты
	TrustProxy bool
	Probes     map[string]Probe
}

type handler struct {
	svc    Service
	log    *slog.Logger
	probes map[string]Probe
}

// New собирает http.Handler со всеми маршрутами и обёртками.
func New(opts Options) http.Handler {
	h := &handler{svc: opts.Service, log: opts.Log, probes: opts.Probes}

	api := http.NewServeMux()
	api.HandleFunc("POST /api/v1/checks", h.createCheck)
	api.HandleFunc("GET /api/v1/checks", h.listChecks)
	api.HandleFunc("GET /api/v1/checks/{id}", h.getCheck)
	api.HandleFunc("GET /api/v1/stats", h.stats)
	api.HandleFunc("GET /api/v1/model", h.model)
	api.HandleFunc("/api/", notFound)

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", h.live)
	root.HandleFunc("GET /readyz", h.ready)
	root.Handle("/api/", withRateLimit(opts.Limiter, opts.TrustProxy)(api))
	root.HandleFunc("/", notFound)

	return chain(root, withRequestID, withAccessLog(opts.Log), withRecover(opts.Log))
}

func notFound(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, r, http.StatusNotFound, "Не найдено", "нет такого адреса API")
}

func (h *handler) createCheck(w http.ResponseWriter, r *http.Request) {
	var req checkRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeRequestError(w, r, err)
		return
	}
	check, err := h.svc.Check(r.Context(), req.URL)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	status := http.StatusOK // вердикт выдан, но в историю не записан
	if check.Saved() {
		status = http.StatusCreated
		w.Header().Set("Location", "/api/v1/checks/"+check.ID.String())
	}
	writeJSON(w, status, toCheckResponse(check))
}

func (h *handler) listChecks(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, "Некорректный запрос", "limit должен быть целым числом")
			return
		}
		limit = n
	}
	items, err := h.svc.Recent(r.Context(), limit)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	resp := listResponse{Items: make([]checkResponse, 0, len(items))}
	for _, c := range items {
		resp.Items = append(resp.Items, toCheckResponse(c))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *handler) getCheck(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "Некорректный запрос", "идентификатор должен быть UUID")
		return
	}
	check, err := h.svc.Get(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toCheckResponse(check))
}

func (h *handler) stats(w http.ResponseWriter, r *http.Request) {
	s, err := h.svc.Stats(r.Context())
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, statsResponse(s))
}

func (h *handler) model(w http.ResponseWriter, r *http.Request) {
	info, err := h.svc.ModelInfo(r.Context())
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, modelResponse(info))
}

// live — процесс жив (liveness): не зависит от базы и ML-сервиса.
func (h *handler) live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

// ready — сервис готов обслуживать запросы (readiness): доступны все зависимости.
func (h *handler) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	resp := healthResponse{Status: "ok", Checks: make(map[string]string, len(h.probes))}
	status := http.StatusOK
	for name, probe := range h.probes {
		if err := probe(ctx); err != nil {
			h.log.WarnContext(ctx, "зависимость не готова", slog.String("dependency", name), slog.Any("error", err))
			resp.Checks[name] = "fail"
			resp.Status, status = "unavailable", http.StatusServiceUnavailable
			continue
		}
		resp.Checks[name] = "ok"
	}
	writeJSON(w, status, resp)
}

// writeServiceError переводит ошибки предметной области в HTTP-статусы.
func (h *handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *checks.InvalidURLError
	switch {
	case errors.As(err, &invalid):
		writeProblem(w, r, http.StatusUnprocessableEntity, "Адрес нельзя оценить", invalid.Reason)
	case errors.Is(err, checks.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "Не найдено", "проверки с таким идентификатором нет")
	case errors.Is(err, checks.ErrClassifierUnavailable):
		h.log.WarnContext(r.Context(), "ML-сервис недоступен", slog.Any("error", err))
		writeProblem(w, r, http.StatusServiceUnavailable, "Модель временно недоступна",
			"повторите попытку через минуту")
	case errors.Is(err, checks.ErrStorageUnavailable):
		h.log.ErrorContext(r.Context(), "база данных недоступна", slog.Any("error", err))
		writeProblem(w, r, http.StatusServiceUnavailable, "История временно недоступна",
			"проверка адресов при этом продолжает работать")
	case errors.Is(err, context.Canceled):
		// клиент закрыл соединение — отвечать некому
		h.log.InfoContext(r.Context(), "запрос отменён клиентом")
	default:
		h.writeInternal(w, r, err)
	}
}
