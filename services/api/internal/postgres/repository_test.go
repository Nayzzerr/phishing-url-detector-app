//go:build integration

// Интеграционные тесты с настоящей PostgreSQL:
//
//	TEST_DATABASE_URL=postgres://... go test -tags integration ./internal/postgres/
package postgres_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/checks"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/postgres"
)

func newRepository(t *testing.T) *postgres.Repository {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL не задан")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	pool, err := postgres.Connect(ctx, url, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool, log); err != nil {
		t.Fatal(err)
	}
	// повторный запуск миграций ничего не меняет
	if err := postgres.Migrate(ctx, pool, log); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "TRUNCATE checks"); err != nil {
		t.Fatal(err)
	}
	return postgres.NewRepository(pool)
}

func TestSaveAndRead(t *testing.T) {
	repo := newRepository(t)
	ctx := context.Background()
	saved, err := repo.Save(ctx, checks.Verdict{
		Host: "paypa1.com", Score: 0.98, IsPhishing: true, Threshold: 0.7, ModelVersion: "1.0.0",
		Reasons: []string{"слова-приманки = 1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Saved() || saved.CreatedAt.IsZero() || saved.ID.Version() != 7 {
		t.Fatalf("ожидалась запись с UUIDv7 и временем создания: %+v", saved)
	}
	if saved.Indicators == nil || len(saved.Indicators) != 0 {
		t.Fatalf("пустой список индикаторов должен читаться как [], получено %#v", saved.Indicators)
	}

	got, err := repo.Get(ctx, saved.ID)
	if err != nil || got.Host != "paypa1.com" || got.Reasons[0] != "слова-приманки = 1" {
		t.Fatalf("прочитано не то, что записано: %+v, %v", got, err)
	}

	if _, err := repo.Get(ctx, uuid.New()); !errors.Is(err, checks.ErrNotFound) {
		t.Fatalf("ожидалась ErrNotFound, получено %v", err)
	}
}

func TestRecentAndStats(t *testing.T) {
	repo := newRepository(t)
	ctx := context.Background()
	for i, host := range []string{"a.com", "b.com", "c.com"} {
		if _, err := repo.Save(ctx, checks.Verdict{Host: host, Score: 0.5, IsPhishing: i == 0, Threshold: 0.7}); err != nil {
			t.Fatal(err)
		}
	}
	recent, err := repo.Recent(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 2 || recent[0].Host != "c.com" {
		t.Fatalf("ожидались две последние проверки, новые первыми: %+v", recent)
	}
	stats, err := repo.Stats(ctx)
	if err != nil || stats != (checks.Stats{Total: 3, Phishing: 1, Last24h: 3}) {
		t.Fatalf("неверная сводка: %+v, %v", stats, err)
	}
}

func TestConstraintsRejectInvalidScore(t *testing.T) {
	repo := newRepository(t)
	if _, err := repo.Save(context.Background(), checks.Verdict{Host: "a.com", Score: 1.5}); err == nil {
		t.Fatal("база должна отклонять оценку вне [0, 1]")
	}
}
