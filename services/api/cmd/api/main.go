// Команда api — REST API сервиса выявления фишинговых URL.
//
// Здесь только сборка зависимостей и жизненный цикл процесса; логика — в internal/.
//
//	api              запуск сервера
//	api healthcheck  проверка живости для HEALTHCHECK в Docker (в образе нет curl)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/checks"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/config"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/httpapi"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/mlclient"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/postgres"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/ratelimit"
)

// version задаётся при сборке: -ldflags "-X main.version=..."
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("сервис остановлен с ошибкой", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("конфигурация: %w", err)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)
	log.Info("запуск", slog.String("version", version), slog.String("addr", cfg.HTTPAddr))

	startCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	pool, err := postgres.Connect(startCtx, cfg.DatabaseURL, log)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := postgres.Migrate(startCtx, pool, log); err != nil {
		return err
	}

	ml, err := mlclient.New(cfg.MLServiceURL, cfg.MLTimeout)
	if err != nil {
		return err
	}
	repo := postgres.NewRepository(pool)
	var limiter *ratelimit.Limiter
	if cfg.RateLimitRPS > 0 {
		limiter = ratelimit.New(cfg.RateLimitRPS, cfg.RateLimitBurst)
	}
	handler := httpapi.New(httpapi.Options{
		Service:    checks.NewService(ml, repo, log),
		Log:        log,
		Limiter:    limiter,
		TrustProxy: cfg.TrustProxy,
		Probes:     map[string]httpapi.Probe{"database": repo.Ping, "ml": ml.Ready},
	})

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second, // защита от медленных клиентов (Slowloris)
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}
	// Плавная остановка: новые соединения не принимаются, начатые запросы завершаются.
	log.Info("остановка по сигналу")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("плавная остановка: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("сервис остановлен")
	return nil
}

func healthcheck() int {
	port := "8080"
	if _, p, err := net.SplitHostPort(os.Getenv("HTTP_ADDR")); err == nil && p != "" {
		port = p
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// адрес — собственный порт процесса на localhost, внешнего ввода здесь нет
	target := "http://127.0.0.1:" + port + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody) //nolint:gosec
	if err != nil {
		return 1
	}
	resp, err := http.DefaultClient.Do(req) //nolint:gosec
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
