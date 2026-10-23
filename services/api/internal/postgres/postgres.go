// Package postgres — хранение истории проверок в PostgreSQL, реализует checks.Repository.
package postgres

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Connect открывает пул соединений и ждёт готовности базы до истечения ctx:
// при одновременном старте контейнеров база может подняться позже API.
func Connect(ctx context.Context, databaseURL string, log *slog.Logger) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("строка подключения: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MaxConnIdleTime = 5 * time.Minute
	// при недоступной базе запрос к истории быстро получает ошибку, а не ждёт
	cfg.ConnConfig.ConnectTimeout = 2 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("пул соединений: %w", err)
	}
	for {
		err = pool.Ping(ctx)
		if err == nil {
			return pool, nil
		}
		log.InfoContext(ctx, "база данных ещё недоступна, повтор", slog.Any("error", err))
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, fmt.Errorf("база данных недоступна: %w", err)
		case <-time.After(time.Second):
		}
	}
}

// Migrate применяет новые миграции. Блокировка в базе не даёт двум экземплярам
// API выполнять миграции одновременно.
func Migrate(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	dir, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, dir, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("миграции: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("миграции: %w", err)
	}
	for _, r := range results {
		log.InfoContext(ctx, "миграция применена", slog.String("file", r.Source.Path), slog.Duration("took", r.Duration))
	}
	return nil
}
