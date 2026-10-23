package checks_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/checks"
)

type fakeClassifier struct {
	calls   []string
	verdict checks.Verdict
	err     error
}

func (f *fakeClassifier) Classify(_ context.Context, url string) (checks.Verdict, error) {
	f.calls = append(f.calls, url)
	return f.verdict, f.err
}

func (f *fakeClassifier) ModelInfo(context.Context) (checks.ModelInfo, error) {
	return checks.ModelInfo{Version: "1.0.0"}, nil
}

type fakeRepo struct {
	saveErr   error
	readErr   error
	lastLimit int
}

func (f *fakeRepo) Save(_ context.Context, v checks.Verdict) (checks.Check, error) {
	if f.saveErr != nil {
		return checks.Check{}, f.saveErr
	}
	return checks.Check{ID: uuid.New(), Verdict: v, CreatedAt: time.Now()}, nil
}

func (f *fakeRepo) Get(context.Context, uuid.UUID) (checks.Check, error) {
	return checks.Check{}, checks.ErrNotFound
}

func (f *fakeRepo) Recent(_ context.Context, limit int) ([]checks.Check, error) {
	f.lastLimit = limit
	return nil, f.readErr
}

func (f *fakeRepo) Stats(context.Context) (checks.Stats, error) { return checks.Stats{}, nil }

func newService(c *fakeClassifier, r *fakeRepo) *checks.Service {
	return checks.NewService(c, r, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestCheckSavesVerdict(t *testing.T) {
	classifier := &fakeClassifier{verdict: checks.Verdict{Host: "paypa1.com", IsPhishing: true}}
	check, err := newService(classifier, &fakeRepo{}).Check(context.Background(), "  http://paypa1.com/login \n")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if !check.Saved() || check.Host != "paypa1.com" {
		t.Fatalf("ожидалась сохранённая проверка, получено %+v", check)
	}
	if classifier.calls[0] != "http://paypa1.com/login" {
		t.Fatalf("адрес должен передаваться без пробелов по краям, передан %q", classifier.calls[0])
	}
}

func TestCheckRejectsBadInputWithoutCallingModel(t *testing.T) {
	cases := map[string]string{
		"пустой":             "   ",
		"слишком длинный":    "http://a.com/" + strings.Repeat("x", checks.MaxURLLength),
		"управляющий символ": "http://a.com/\x00",
		"не UTF-8":           "http://a.com/\xff",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			classifier := &fakeClassifier{}
			_, err := newService(classifier, &fakeRepo{}).Check(context.Background(), input)
			if !checks.IsInvalidURL(err) {
				t.Fatalf("ожидалась InvalidURLError, получено %v", err)
			}
			if len(classifier.calls) != 0 {
				t.Fatal("модель не должна вызываться для заведомо негодного адреса")
			}
		})
	}
}

func TestCheckPropagatesClassifierErrors(t *testing.T) {
	classifier := &fakeClassifier{err: checks.ErrClassifierUnavailable}
	_, err := newService(classifier, &fakeRepo{}).Check(context.Background(), "a.com")
	if !errors.Is(err, checks.ErrClassifierUnavailable) {
		t.Fatalf("ожидалась ErrClassifierUnavailable, получено %v", err)
	}
}

func TestCheckReturnsVerdictWhenStorageFails(t *testing.T) {
	classifier := &fakeClassifier{verdict: checks.Verdict{Host: "a.com"}}
	repo := &fakeRepo{saveErr: errors.New("нет соединения с базой")}
	check, err := newService(classifier, repo).Check(context.Background(), "a.com")
	if err != nil {
		t.Fatalf("сбой хранилища не должен лишать пользователя вердикта: %v", err)
	}
	if check.Saved() || check.Host != "a.com" {
		t.Fatalf("ожидался несохранённый вердикт, получено %+v", check)
	}
}

func TestStorageFailuresAreMarked(t *testing.T) {
	svc := newService(&fakeClassifier{}, &fakeRepo{readErr: errors.New("connection refused")})
	if _, err := svc.Recent(context.Background(), 10); !errors.Is(err, checks.ErrStorageUnavailable) {
		t.Fatalf("сбой базы должен помечаться ErrStorageUnavailable, получено %v", err)
	}
	if _, err := svc.Get(context.Background(), uuid.New()); !errors.Is(err, checks.ErrNotFound) || errors.Is(err, checks.ErrStorageUnavailable) {
		t.Fatalf("«не найдено» — не сбой хранилища, получено %v", err)
	}
}

func TestRecentClampsLimit(t *testing.T) {
	cases := map[int]int{0: checks.DefaultRecentLimit, -5: checks.DefaultRecentLimit, 7: 7, 1000: checks.MaxRecentLimit}
	for input, want := range cases {
		repo := &fakeRepo{}
		if _, err := newService(&fakeClassifier{}, repo).Recent(context.Background(), input); err != nil {
			t.Fatal(err)
		}
		if repo.lastLimit != want {
			t.Errorf("limit=%d: ожидалось %d, передано %d", input, want, repo.lastLimit)
		}
	}
}
