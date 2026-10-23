package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/checks"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/httpapi"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/ratelimit"
)

var savedID = uuid.MustParse("01929f8e-7b3a-7c4d-8e5f-0a1b2c3d4e5f")

type fakeService struct {
	checkErr error
	unsaved  bool
	panicMsg string
}

func (f *fakeService) Check(_ context.Context, url string) (checks.Check, error) {
	if f.panicMsg != "" {
		panic(f.panicMsg)
	}
	if f.checkErr != nil {
		return checks.Check{}, f.checkErr
	}
	c := checks.Check{Verdict: checks.Verdict{Host: url, Score: 0.9, IsPhishing: true}}
	if !f.unsaved {
		c.ID, c.CreatedAt = savedID, time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	}
	return c, nil
}

func (f *fakeService) Get(_ context.Context, id uuid.UUID) (checks.Check, error) {
	if id != savedID {
		return checks.Check{}, checks.ErrNotFound
	}
	return checks.Check{ID: id, Verdict: checks.Verdict{Host: "a.com"}}, nil
}

func (f *fakeService) Recent(context.Context, int) ([]checks.Check, error) {
	return nil, f.checkErr
}

func (f *fakeService) Stats(context.Context) (checks.Stats, error) {
	return checks.Stats{Total: 10, Phishing: 4, Last24h: 2}, nil
}

func (f *fakeService) ModelInfo(context.Context) (checks.ModelInfo, error) {
	return checks.ModelInfo{}, checks.ErrClassifierUnavailable
}

func newServer(svc httpapi.Service, opts ...func(*httpapi.Options)) http.Handler {
	o := httpapi.Options{
		Service: svc,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Probes:  map[string]httpapi.Probe{"database": func(context.Context) error { return nil }},
	}
	for _, apply := range opts {
		apply(&o)
	}
	return httpapi.New(o)
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("ответ не JSON: %v\n%s", err, rec.Body.String())
	}
	return v
}

type problemBody struct {
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	RequestID string `json:"request_id"`
}

func TestCreateCheck(t *testing.T) {
	rec := do(newServer(&fakeService{}), http.MethodPost, "/api/v1/checks", `{"url":"paypa1.com"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался 201, получен %d: %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Location") != "/api/v1/checks/"+savedID.String() {
		t.Fatalf("неверный Location: %q", rec.Header().Get("Location"))
	}
	body := decode[map[string]any](t, rec)
	if body["id"] != savedID.String() || body["is_phishing"] != true {
		t.Fatalf("неверное тело ответа: %v", body)
	}
	if reasons, ok := body["reasons"].([]any); !ok || len(reasons) != 0 {
		t.Fatalf("пустые причины должны быть массивом [], а не null: %v", body["reasons"])
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("в ответе нет X-Request-ID")
	}
}

func TestCreateCheckUnsavedReturns200WithoutID(t *testing.T) {
	rec := do(newServer(&fakeService{unsaved: true}), http.MethodPost, "/api/v1/checks", `{"url":"a.com"}`)
	body := decode[map[string]any](t, rec)
	if rec.Code != http.StatusOK || body["id"] != nil || body["created_at"] != nil {
		t.Fatalf("несохранённая проверка: ожидался 200 без id и created_at, получено %d %v", rec.Code, body)
	}
}

func TestCreateCheckErrors(t *testing.T) {
	cases := []struct {
		name        string
		svc         *fakeService
		body        string
		contentType string
		want        int
	}{
		{"битый JSON", &fakeService{}, `{"url":`, "application/json", http.StatusBadRequest},
		{"лишнее поле", &fakeService{}, `{"url":"a.com","x":1}`, "application/json", http.StatusBadRequest},
		{"два объекта", &fakeService{}, `{"url":"a.com"}{}`, "application/json", http.StatusBadRequest},
		{"не JSON", &fakeService{}, `url=a.com`, "application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
		{"слишком большое тело", &fakeService{}, `{"url":"` + strings.Repeat("a", 20000) + `"}`, "application/json", http.StatusRequestEntityTooLarge},
		{"некорректный адрес", &fakeService{checkErr: &checks.InvalidURLError{Reason: "адрес пустой"}}, `{"url":""}`, "application/json", http.StatusUnprocessableEntity},
		{"модель недоступна", &fakeService{checkErr: checks.ErrClassifierUnavailable}, `{"url":"a.com"}`, "application/json", http.StatusServiceUnavailable},
		{"неизвестная ошибка", &fakeService{checkErr: errors.New("секретная подробность")}, `{"url":"a.com"}`, "application/json", http.StatusInternalServerError},
		{"паника", &fakeService{panicMsg: "сбой"}, `{"url":"a.com"}`, "application/json", http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/checks", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			rec := httptest.NewRecorder()
			newServer(tc.svc).ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("ожидался %d, получен %d: %s", tc.want, rec.Code, rec.Body)
			}
			if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") {
				t.Fatalf("ошибка должна быть в формате problem+json, получено %q", rec.Header().Get("Content-Type"))
			}
			p := decode[problemBody](t, rec)
			if p.Status != tc.want || p.RequestID == "" {
				t.Fatalf("неполное описание ошибки: %+v", p)
			}
			if strings.Contains(rec.Body.String(), "секретная") {
				t.Fatal("внутренние подробности не должны попадать в ответ")
			}
		})
	}
}

func TestGetCheck(t *testing.T) {
	h := newServer(&fakeService{})
	if rec := do(h, http.MethodGet, "/api/v1/checks/"+savedID.String(), ""); rec.Code != http.StatusOK {
		t.Fatalf("ожидался 200, получен %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/api/v1/checks/"+uuid.NewString(), ""); rec.Code != http.StatusNotFound {
		t.Fatalf("ожидался 404, получен %d", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/api/v1/checks/123", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("ожидался 400, получен %d", rec.Code)
	}
}

func TestListChecks(t *testing.T) {
	h := newServer(&fakeService{})
	rec := do(h, http.MethodGet, "/api/v1/checks?limit=5", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"items":[]}` {
		t.Fatalf("пустая история должна быть {\"items\":[]}, получено %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, http.MethodGet, "/api/v1/checks?limit=много", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("ожидался 400, получен %d", rec.Code)
	}
	down := newServer(&fakeService{checkErr: checks.ErrStorageUnavailable})
	if rec := do(down, http.MethodGet, "/api/v1/checks", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("недоступная база: ожидался 503, получен %d", rec.Code)
	}
}

func TestStatsAndModel(t *testing.T) {
	h := newServer(&fakeService{})
	stats := decode[map[string]int](t, do(h, http.MethodGet, "/api/v1/stats", ""))
	if stats["total"] != 10 || stats["phishing"] != 4 || stats["last_24h"] != 2 {
		t.Fatalf("неверная сводка: %v", stats)
	}
	if rec := do(h, http.MethodGet, "/api/v1/model", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("недоступная модель: ожидался 503, получен %d", rec.Code)
	}
}

func TestUnknownRoute(t *testing.T) {
	for _, path := range []string{"/api/v1/nope", "/admin"} {
		rec := do(newServer(&fakeService{}), http.MethodGet, path, "")
		if rec.Code != http.StatusNotFound || decode[problemBody](t, rec).Status != http.StatusNotFound {
			t.Fatalf("%s: ожидался 404 в формате problem+json, получен %d", path, rec.Code)
		}
	}
}

func TestHealth(t *testing.T) {
	h := newServer(&fakeService{}, func(o *httpapi.Options) {
		o.Probes["ml"] = func(context.Context) error { return errors.New("нет ответа") }
	})
	if rec := do(h, http.MethodGet, "/healthz", ""); rec.Code != http.StatusOK {
		t.Fatalf("liveness не должен зависеть от зависимостей, получен %d", rec.Code)
	}
	rec := do(h, http.MethodGet, "/readyz", "")
	body := decode[map[string]any](t, rec)
	if rec.Code != http.StatusServiceUnavailable || body["checks"].(map[string]any)["ml"] != "fail" {
		t.Fatalf("readiness должен сообщать о неготовой зависимости: %d %v", rec.Code, body)
	}
}

func TestRateLimit(t *testing.T) {
	h := newServer(&fakeService{}, func(o *httpapi.Options) {
		o.Limiter = ratelimit.New(0.001, 2)
		o.TrustProxy = true
	})
	request := func(clientIP string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/stats", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113.99, "+clientIP)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	codes := []int{request("198.51.100.1"), request("198.51.100.1"), request("198.51.100.1")}
	if codes[0] != http.StatusOK || codes[1] != http.StatusOK || codes[2] != http.StatusTooManyRequests {
		t.Fatalf("ожидалось 200, 200, 429 — получено %v", codes)
	}
	if code := request("198.51.100.2"); code != http.StatusOK {
		t.Fatalf("другой клиент не должен попадать под чужой лимит, получен %d", code)
	}
	if rec := do(h, http.MethodGet, "/healthz", ""); rec.Code != http.StatusOK {
		t.Fatal("проверки здоровья не ограничиваются")
	}
}

func TestIncomingRequestIDIsSanitized(t *testing.T) {
	h := newServer(&fakeService{})
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Request-ID", "ok-id_1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Request-ID") != "ok-id_1" {
		t.Fatal("корректный входящий идентификатор должен сохраняться")
	}
	req.Header.Set("X-Request-ID", "bad\nid")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Request-ID"); got == "bad\nid" || len(got) != 32 {
		t.Fatalf("недопустимый идентификатор должен заменяться новым, получено %q", got)
	}
}
