package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/checks"
)

// Repository хранит проверки в таблице checks. Все запросы параметризованы:
// значения передаются отдельно от текста SQL, поэтому SQL-инъекция невозможна.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

const columns = `id, host, score, is_phishing, threshold, model_version, reasons, indicators, created_at`

func (r *Repository) Save(ctx context.Context, v checks.Verdict) (checks.Check, error) {
	row := r.pool.QueryRow(ctx, `
		INSERT INTO checks (host, score, is_phishing, threshold, model_version, reasons, indicators)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+columns,
		v.Host, v.Score, v.IsPhishing, v.Threshold, v.ModelVersion, list(v.Reasons), list(v.Indicators))
	check, err := scanCheck(row)
	if err != nil {
		return checks.Check{}, fmt.Errorf("сохранение проверки: %w", err)
	}
	return check, nil
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (checks.Check, error) {
	check, err := scanCheck(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM checks WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return checks.Check{}, checks.ErrNotFound
	}
	if err != nil {
		return checks.Check{}, fmt.Errorf("чтение проверки: %w", err)
	}
	return check, nil
}

func (r *Repository) Recent(ctx context.Context, limit int) ([]checks.Check, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM checks ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("чтение истории: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (checks.Check, error) { return scanCheck(row) })
	if err != nil {
		return nil, fmt.Errorf("чтение истории: %w", err)
	}
	return items, nil
}

func (r *Repository) Stats(ctx context.Context) (checks.Stats, error) {
	var s checks.Stats
	err := r.pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE is_phishing),
		       count(*) FILTER (WHERE created_at > now() - interval '24 hours')
		FROM checks`).Scan(&s.Total, &s.Phishing, &s.Last24h)
	if err != nil {
		return checks.Stats{}, fmt.Errorf("сводка: %w", err)
	}
	return s, nil
}

// Ping проверяет соединение с базой (для /readyz).
func (r *Repository) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}

func scanCheck(row pgx.Row) (checks.Check, error) {
	var c checks.Check
	err := row.Scan(&c.ID, &c.Host, &c.Score, &c.IsPhishing, &c.Threshold, &c.ModelVersion,
		&c.Reasons, &c.Indicators, &c.CreatedAt)
	return c, err
}

// list заменяет nil на пустой список: в jsonb пишется [], а не null.
func list(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

var _ checks.Repository = (*Repository)(nil)
