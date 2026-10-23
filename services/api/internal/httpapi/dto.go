package httpapi

import (
	"time"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/checks"
)

// Структуры ответов отделены от предметной области: формат API меняется
// независимо от внутренних типов.

type checkRequest struct {
	URL string `json:"url"`
}

type checkResponse struct {
	ID           string    `json:"id,omitempty"` // пусто — проверка не сохранена в историю
	Host         string    `json:"host"`
	Score        float64   `json:"score"`
	IsPhishing   bool      `json:"is_phishing"`
	Threshold    float64   `json:"threshold"`
	ModelVersion string    `json:"model_version"`
	Reasons      []string  `json:"reasons"`
	Indicators   []string  `json:"indicators"`
	CreatedAt    time.Time `json:"created_at,omitzero"`
}

func toCheckResponse(c checks.Check) checkResponse {
	resp := checkResponse{
		Host:         c.Host,
		Score:        c.Score,
		IsPhishing:   c.IsPhishing,
		Threshold:    c.Threshold,
		ModelVersion: c.ModelVersion,
		Reasons:      nonNil(c.Reasons),
		Indicators:   nonNil(c.Indicators),
		CreatedAt:    c.CreatedAt,
	}
	if c.Saved() {
		resp.ID = c.ID.String()
	}
	return resp
}

type listResponse struct {
	Items []checkResponse `json:"items"`
}

type statsResponse struct {
	Total    int64 `json:"total"`
	Phishing int64 `json:"phishing"`
	Last24h  int64 `json:"last_24h"`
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

type healthResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks,omitempty"`
}

func nonNil(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}
