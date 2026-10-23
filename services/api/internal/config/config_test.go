package config_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/config"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestDefaults(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://u:p@db/app"}))
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.MLServiceURL != "http://ml:8000" || cfg.MLTimeout != 5*time.Second {
		t.Fatalf("неверные значения по умолчанию: %+v", cfg)
	}
	if !cfg.TrustProxy || cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("неверные значения по умолчанию: %+v", cfg)
	}
}

func TestOverrides(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{
		"DATABASE_URL":   "postgres://u:p@db/app",
		"ML_TIMEOUT":     "750ms",
		"RATE_LIMIT_RPS": "0",
		"LOG_LEVEL":      "debug",
		"TRUST_PROXY":    "false",
	}))
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if cfg.MLTimeout != 750*time.Millisecond || cfg.RateLimitRPS != 0 || cfg.LogLevel != slog.LevelDebug || cfg.TrustProxy {
		t.Fatalf("переопределения не применились: %+v", cfg)
	}
}

func TestAllErrorsAreReported(t *testing.T) {
	_, err := config.Load(env(map[string]string{
		"ML_TIMEOUT":     "скоро",
		"ML_SERVICE_URL": "ml",
		"RATE_LIMIT_RPS": "-1",
	}))
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	for _, key := range []string{"DATABASE_URL", "ML_TIMEOUT", "ML_SERVICE_URL", "RATE_LIMIT_*"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("в ошибке нет упоминания %s: %v", key, err)
		}
	}
}
