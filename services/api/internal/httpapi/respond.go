package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/requestid"
)

// maxBodyBytes — предел тела запроса: адрес не длиннее 2048 символов, остальное — запас.
const maxBodyBytes = 16 << 10

// problem — ошибка в формате RFC 9457 (application/problem+json).
type problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // клиент мог отключиться — исправить уже нечего
}

func writeProblem(w http.ResponseWriter, r *http.Request, status int, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem{
		Type:      "about:blank",
		Title:     title,
		Status:    status,
		Detail:    detail,
		RequestID: requestid.From(r.Context()),
	})
}

// requestError — ошибка разбора запроса с готовым HTTP-статусом.
type requestError struct {
	status int
	msg    string
}

func (e *requestError) Error() string { return e.msg }

// decodeJSON читает JSON-тело: проверяет тип содержимого, размер и лишние поля.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return &requestError{http.StatusUnsupportedMediaType, "ожидается Content-Type: application/json"}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return &requestError{http.StatusRequestEntityTooLarge, fmt.Sprintf("тело запроса больше %d байт", maxBodyBytes)}
		}
		return &requestError{http.StatusBadRequest, "некорректный JSON: " + err.Error()}
	}
	if dec.More() {
		return &requestError{http.StatusBadRequest, "после JSON-объекта есть лишние данные"}
	}
	return nil
}

func (h *handler) writeRequestError(w http.ResponseWriter, r *http.Request, err error) {
	var reqErr *requestError
	if errors.As(err, &reqErr) {
		writeProblem(w, r, reqErr.status, "Некорректный запрос", reqErr.msg)
		return
	}
	h.writeInternal(w, r, err)
}

func (h *handler) writeInternal(w http.ResponseWriter, r *http.Request, err error) {
	h.log.ErrorContext(r.Context(), "ошибка обработки запроса", slog.Any("error", err))
	writeProblem(w, r, http.StatusInternalServerError, "Внутренняя ошибка сервиса", "")
}
