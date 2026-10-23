// Package config читает настройки сервиса из переменных окружения.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"
)

// Config — настройки API. Значения по умолчанию подходят для docker compose.
type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	MLServiceURL    string
	MLTimeout       time.Duration
	RateLimitRPS    float64 // запросов в секунду на клиента; 0 — без ограничения
	RateLimitBurst  int
	TrustProxy      bool // брать адрес клиента из X-Forwarded-For (API стоит за Caddy)
	LogLevel        slog.Level
	ShutdownTimeout time.Duration
}

// Load собирает конфигурацию; getenv передаётся явно, чтобы тесты не трогали окружение.
// Все ошибки возвращаются вместе, а не по одной.
func Load(getenv func(string) string) (Config, error) {
	p := parser{getenv: getenv}
	cfg := Config{
		HTTPAddr:        p.str("HTTP_ADDR", ":8080"),
		DatabaseURL:     p.str("DATABASE_URL", ""),
		MLServiceURL:    p.str("ML_SERVICE_URL", "http://ml:8000"),
		MLTimeout:       p.duration("ML_TIMEOUT", 5*time.Second),
		RateLimitRPS:    p.float("RATE_LIMIT_RPS", 5),
		RateLimitBurst:  p.int("RATE_LIMIT_BURST", 20),
		TrustProxy:      p.bool("TRUST_PROXY", true),
		LogLevel:        p.level("LOG_LEVEL", slog.LevelInfo),
		ShutdownTimeout: p.duration("SHUTDOWN_TIMEOUT", 10*time.Second),
	}
	if cfg.DatabaseURL == "" {
		p.fail("DATABASE_URL", "обязательна")
	}
	if u, err := url.Parse(cfg.MLServiceURL); err != nil || u.Scheme == "" || u.Host == "" {
		p.fail("ML_SERVICE_URL", "ожидается адрес вида http://host:port")
	}
	if cfg.MLTimeout <= 0 {
		p.fail("ML_TIMEOUT", "должна быть больше нуля")
	}
	if cfg.RateLimitRPS < 0 || cfg.RateLimitBurst < 1 {
		p.fail("RATE_LIMIT_*", "RPS ≥ 0 и BURST ≥ 1")
	}
	return cfg, errors.Join(p.errs...)
}

type parser struct {
	getenv func(string) string
	errs   []error
}

func (p *parser) fail(key, msg string) {
	p.errs = append(p.errs, fmt.Errorf("%s: %s", key, msg))
}

func (p *parser) str(key, def string) string {
	if v := p.getenv(key); v != "" {
		return v
	}
	return def
}

// get разбирает значение функцией parse или возвращает def, если переменная не задана.
func get[T any](p *parser, key string, def T, parse func(string) (T, error)) T {
	raw := p.getenv(key)
	if raw == "" {
		return def
	}
	v, err := parse(raw)
	if err != nil {
		p.fail(key, fmt.Sprintf("некорректное значение %q", raw))
		return def
	}
	return v
}

func (p *parser) duration(key string, def time.Duration) time.Duration {
	return get(p, key, def, time.ParseDuration)
}

func (p *parser) float(key string, def float64) float64 {
	return get(p, key, def, func(s string) (float64, error) { return strconv.ParseFloat(s, 64) })
}

func (p *parser) int(key string, def int) int {
	return get(p, key, def, strconv.Atoi)
}

func (p *parser) bool(key string, def bool) bool {
	return get(p, key, def, strconv.ParseBool)
}

func (p *parser) level(key string, def slog.Level) slog.Level {
	return get(p, key, def, func(s string) (slog.Level, error) {
		var level slog.Level
		err := level.UnmarshalText([]byte(s))
		return level, err
	})
}
