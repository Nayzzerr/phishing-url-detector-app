package httpapi

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/ratelimit"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/requestid"
)

type middleware func(http.Handler) http.Handler

// chain применяет обёртки так, что первая в списке — внешняя.
func chain(h http.Handler, mws ...middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// validRequestID — допустимый входящий идентификатор: короткий, без управляющих символов.
var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// withRequestID берёт идентификатор из заголовка или создаёт новый и возвращает его клиенту.
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(requestid.Header)
		if !validRequestID.MatchString(id) {
			id = requestid.New()
		}
		w.Header().Set(requestid.Header, id)
		next.ServeHTTP(w, r.WithContext(requestid.With(r.Context(), id)))
	})
}

// statusRecorder запоминает код ответа для журнала.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// withAccessLog пишет в журнал строку на каждый запрос.
func withAccessLog(log *slog.Logger) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			level := slog.LevelInfo
			if rec.status >= http.StatusInternalServerError {
				level = slog.LevelError
			}
			log.LogAttrs(r.Context(), level, "запрос",
				slog.String("request_id", requestid.From(r.Context())),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Float64("duration_ms", float64(time.Since(started).Microseconds())/1000),
			)
		})
	}
}

// withRecover превращает панику обработчика в ответ 500 вместо обрыва соединения.
func withRecover(log *slog.Logger) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(rec) // штатный способ прервать ответ — пробрасываем дальше
				}
				log.ErrorContext(r.Context(), "паника в обработчике",
					slog.Any("panic", rec), slog.String("stack", string(debug.Stack())))
				writeProblem(w, r, http.StatusInternalServerError, "Внутренняя ошибка сервиса", "")
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// withRateLimit отвечает 429, если клиент превысил частоту запросов.
func withRateLimit(limiter *ratelimit.Limiter, trustProxy bool) middleware {
	return func(next http.Handler) http.Handler {
		if limiter == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !limiter.Allow(clientIP(r, trustProxy)) {
				w.Header().Set("Retry-After", "1")
				writeProblem(w, r, http.StatusTooManyRequests, "Слишком много запросов",
					"повторите попытку через несколько секунд")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIP определяет адрес клиента. За обратным прокси (Caddy) это последний
// адрес в X-Forwarded-For — его дописал сам прокси, подделать его клиент не может.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if values := r.Header.Values("X-Forwarded-For"); len(values) > 0 {
			parts := strings.Split(values[len(values)-1], ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
