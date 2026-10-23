// Package checks — предметная область сервиса: проверка URL моделью и история проверок.
//
// Пакет не зависит от HTTP, базы данных и ML-сервиса: они подключаются через
// интерфейсы Classifier и Repository, которые объявлены здесь, у потребителя.
package checks

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Verdict — оценка адреса моделью.
type Verdict struct {
	Host         string
	Score        float64 // вероятность фишинга от 0 до 1
	IsPhishing   bool    // Score не меньше рабочего порога
	Threshold    float64
	ModelVersion string
	Reasons      []string // признаки, сильнее всего повлиявшие на решение
	Indicators   []string // подозрительные детали полного адреса, не входящие в оценку
}

// Check — сохранённая проверка. Полный URL не хранится: путь и параметры могут
// содержать личные данные (токены, адреса почты), а модель оценивает только хост.
type Check struct {
	ID uuid.UUID // uuid.Nil — проверка не сохранена (база недоступна)
	Verdict
	CreatedAt time.Time
}

// Saved сообщает, записана ли проверка в историю.
func (c Check) Saved() bool { return c.ID != uuid.Nil }

// Stats — сводка по истории проверок.
type Stats struct {
	Total    int64
	Phishing int64
	Last24h  int64
}

// ModelInfo — сведения о версии модели, которую использует ML-сервис.
type ModelInfo struct {
	Name         string
	Version      string
	Threshold    float64
	OperatingFPR float64
	Created      string
	Dataset      string
	Metrics      map[string]float64
}

var (
	// ErrNotFound — проверки с таким идентификатором нет.
	ErrNotFound = errors.New("проверка не найдена")
	// ErrClassifierUnavailable — ML-сервис не ответил или ответил ошибкой.
	ErrClassifierUnavailable = errors.New("ML-сервис недоступен")
	// ErrStorageUnavailable — история недоступна (сбой базы данных).
	ErrStorageUnavailable = errors.New("история проверок недоступна")
)

// InvalidURLError — адрес нельзя оценить: пустой, слишком длинный или без имени хоста.
type InvalidURLError struct {
	Reason string
}

func (e *InvalidURLError) Error() string { return "некорректный URL: " + e.Reason }
