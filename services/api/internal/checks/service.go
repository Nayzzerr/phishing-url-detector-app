package checks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// MaxURLLength совпадает с ограничением модели: длиннее — отказ, а не обрезка.
const MaxURLLength = 2048

// Границы размера страницы истории.
const (
	DefaultRecentLimit = 20
	MaxRecentLimit     = 100
)

// storageTimeout ограничивает обращение к истории: при сбое базы ответ
// приходит за секунды, а проверка адреса не ждёт запись в историю.
const storageTimeout = 2 * time.Second

// Classifier оценивает адрес моделью (реализация — HTTP-клиент ML-сервиса).
type Classifier interface {
	Classify(ctx context.Context, url string) (Verdict, error)
	ModelInfo(ctx context.Context) (ModelInfo, error)
}

// Repository хранит историю проверок (реализация — PostgreSQL).
type Repository interface {
	Save(ctx context.Context, v Verdict) (Check, error)
	Get(ctx context.Context, id uuid.UUID) (Check, error)
	Recent(ctx context.Context, limit int) ([]Check, error)
	Stats(ctx context.Context) (Stats, error)
}

// Service — сценарии использования: проверить адрес, показать историю и сводку.
type Service struct {
	classifier Classifier
	repo       Repository
	log        *slog.Logger
}

func NewService(classifier Classifier, repo Repository, log *slog.Logger) *Service {
	return &Service{classifier: classifier, repo: repo, log: log}
}

// Check оценивает адрес и записывает результат в историю.
//
// Если запись не удалась, пользователь всё равно получает вердикт: история
// вторична по отношению к самой проверке. Такая проверка возвращается с uuid.Nil.
func (s *Service) Check(ctx context.Context, rawURL string) (Check, error) {
	url, err := normalizeURL(rawURL)
	if err != nil {
		return Check{}, err
	}
	verdict, err := s.classifier.Classify(ctx, url)
	if err != nil {
		return Check{}, fmt.Errorf("оценка адреса: %w", err)
	}
	saveCtx, cancel := context.WithTimeout(ctx, storageTimeout)
	defer cancel()
	check, err := s.repo.Save(saveCtx, verdict)
	if err != nil {
		s.log.WarnContext(ctx, "проверка не сохранена в историю", slog.Any("error", err))
		return Check{Verdict: verdict}, nil
	}
	return check, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Check, error) {
	ctx, cancel := context.WithTimeout(ctx, storageTimeout)
	defer cancel()
	check, err := s.repo.Get(ctx, id)
	return check, storageError(err)
}

// Recent возвращает последние проверки; limit приводится к допустимому диапазону.
func (s *Service) Recent(ctx context.Context, limit int) ([]Check, error) {
	switch {
	case limit <= 0:
		limit = DefaultRecentLimit
	case limit > MaxRecentLimit:
		limit = MaxRecentLimit
	}
	ctx, cancel := context.WithTimeout(ctx, storageTimeout)
	defer cancel()
	items, err := s.repo.Recent(ctx, limit)
	return items, storageError(err)
}

func (s *Service) Stats(ctx context.Context) (Stats, error) {
	ctx, cancel := context.WithTimeout(ctx, storageTimeout)
	defer cancel()
	stats, err := s.repo.Stats(ctx)
	return stats, storageError(err)
}

// storageError помечает сбой хранилища, чтобы HTTP-слой ответил 503, а не 500.
// «Не найдено» и отмена запроса клиентом сбоем не считаются.
func storageError(err error) error {
	if err == nil || errors.Is(err, ErrNotFound) || errors.Is(err, context.Canceled) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrStorageUnavailable, err)
}

func (s *Service) ModelInfo(ctx context.Context) (ModelInfo, error) {
	return s.classifier.ModelInfo(ctx)
}

// normalizeURL отсекает заведомо негодный ввод до обращения к модели.
// Разбор адреса и выделение хоста выполняет сама модель — в одном месте.
func normalizeURL(raw string) (string, error) {
	url := strings.TrimSpace(raw)
	switch {
	case url == "":
		return "", &InvalidURLError{Reason: "адрес пустой"}
	case !utf8.ValidString(url):
		return "", &InvalidURLError{Reason: "адрес не в кодировке UTF-8"}
	case utf8.RuneCountInString(url) > MaxURLLength:
		return "", &InvalidURLError{Reason: fmt.Sprintf("адрес длиннее %d символов", MaxURLLength)}
	case strings.ContainsFunc(url, unicode.IsControl):
		return "", &InvalidURLError{Reason: "адрес содержит управляющие символы"}
	}
	return url, nil
}

// IsInvalidURL сообщает, вызвана ли ошибка некорректным адресом.
func IsInvalidURL(err error) bool {
	var invalid *InvalidURLError
	return errors.As(err, &invalid)
}
