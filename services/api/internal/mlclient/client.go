// Package mlclient — HTTP-клиент ML-сервиса, реализует checks.Classifier.
package mlclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/checks"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/requestid"
)

const (
	maxResponseBytes = 1 << 20 // ответ модели — несколько килобайт; больше — ошибка
	attempts         = 3       // оценка идемпотентна, поэтому временные сбои можно повторить
	retryDelay       = 150 * time.Millisecond
	dialTimeout      = time.Second
)

// Client обращается к ML-сервису по HTTP.
type Client struct {
	base *url.URL
	http *http.Client
}

// New создаёт клиент; timeout ограничивает одну попытку запроса.
func New(baseURL string, timeout time.Duration) (*Client, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("адрес ML-сервиса: %w", err)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// Остановленный контейнер должен давать быстрый отказ: на поиск имени
	// и установку соединения — не больше секунды, а не весь таймаут попытки.
	transport.DialContext = (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext
	// По умолчанию переиспользуются только 2 соединения; под нагрузкой это лишние подключения.
	transport.MaxIdleConnsPerHost = 32
	return &Client{base: base, http: &http.Client{Timeout: timeout, Transport: transport}}, nil
}

type predictResponse struct {
	Host         string   `json:"host"`
	Score        float64  `json:"score"`
	IsPhishing   bool     `json:"is_phishing"`
	Threshold    float64  `json:"threshold"`
	ModelVersion string   `json:"model_version"`
	Reasons      []string `json:"reasons"`
	Indicators   []string `json:"indicators"`
}

type modelResponse struct {
	Name         string             `json:"name"`
	Version      string             `json:"version"`
	Threshold    float64            `json:"threshold"`
	OperatingFPR float64            `json:"operating_fpr"`
	Created      string             `json:"created"`
	Dataset      string             `json:"dataset"`
	Metrics      map[string]float64 `json:"metrics"`
}

type problem struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// Classify оценивает адрес. Ответ 422 означает, что модель не смогла выделить хост.
func (c *Client) Classify(ctx context.Context, rawURL string) (checks.Verdict, error) {
	body, err := json.Marshal(map[string]string{"url": rawURL})
	if err != nil {
		return checks.Verdict{}, err
	}
	var out predictResponse
	if err := c.do(ctx, http.MethodPost, "/v1/predict", body, &out); err != nil {
		return checks.Verdict{}, err
	}
	if out.Score < 0 || out.Score > 1 || out.Host == "" {
		return checks.Verdict{}, fmt.Errorf("%w: некорректный ответ модели", checks.ErrClassifierUnavailable)
	}
	return checks.Verdict{
		Host:         out.Host,
		Score:        out.Score,
		IsPhishing:   out.IsPhishing,
		Threshold:    out.Threshold,
		ModelVersion: out.ModelVersion,
		Reasons:      nonNil(out.Reasons),
		Indicators:   nonNil(out.Indicators),
	}, nil
}

// ModelInfo возвращает версию модели и её метрики.
func (c *Client) ModelInfo(ctx context.Context) (checks.ModelInfo, error) {
	var out modelResponse
	if err := c.do(ctx, http.MethodGet, "/v1/model", nil, &out); err != nil {
		return checks.ModelInfo{}, err
	}
	return checks.ModelInfo(out), nil
}

// Ready проверяет, что ML-сервис загрузил модель (для /readyz).
func (c *Client) Ready(ctx context.Context) error {
	return c.do(ctx, http.MethodGet, "/health/ready", nil, nil)
}

// do выполняет запрос с повтором при временных сбоях (сеть, 502–504).
func (c *Client) do(ctx context.Context, method, path string, body []byte, out any) error {
	var lastErr error
	for attempt := range attempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return fmt.Errorf("%w: %w", checks.ErrClassifierUnavailable, ctx.Err())
			case <-time.After(retryDelay * time.Duration(attempt)):
			}
		}
		retry, err := c.once(ctx, method, path, body, out)
		if err == nil || !retry {
			return err
		}
		lastErr = err
	}
	return lastErr
}

func (c *Client) once(ctx context.Context, method, path string, body []byte, out any) (retry bool, err error) {
	var reader io.Reader = http.NoBody
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.JoinPath(path).String(), reader)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if id := requestid.From(ctx); id != "" {
		req.Header.Set(requestid.Header, id)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// сеть или таймаут попытки; отмену запроса клиентом не повторяем
		return ctx.Err() == nil, fmt.Errorf("%w: %w", checks.ErrClassifierUnavailable, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return true, fmt.Errorf("%w: чтение ответа: %w", checks.ErrClassifierUnavailable, err)
	}

	switch resp.StatusCode {
	case http.StatusOK:
		if out == nil {
			return false, nil
		}
		if err := json.Unmarshal(payload, out); err != nil {
			return false, fmt.Errorf("%w: ответ не в формате JSON: %w", checks.ErrClassifierUnavailable, err)
		}
		return false, nil
	case http.StatusUnprocessableEntity:
		var p problem
		_ = json.Unmarshal(payload, &p)
		return false, &checks.InvalidURLError{Reason: firstNonEmpty(p.Detail, p.Title, "модель не смогла разобрать адрес")}
	default:
		retry := resp.StatusCode == http.StatusBadGateway ||
			resp.StatusCode == http.StatusServiceUnavailable ||
			resp.StatusCode == http.StatusGatewayTimeout
		return retry, fmt.Errorf("%w: %s %s → HTTP %d", checks.ErrClassifierUnavailable, method, path, resp.StatusCode)
	}
}

func nonNil(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// Проверка на этапе компиляции: Client реализует порт предметной области.
var _ checks.Classifier = (*Client)(nil)
