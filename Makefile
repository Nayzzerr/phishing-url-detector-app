# Частые команды. Запуск всего сервиса требует только Docker;
# для тестов нужны Go, uv (Python) и Node.js.

.DEFAULT_GOAL := help
COMPOSE := docker compose

.PHONY: help up down logs ps smoke backup test test-api test-api-integration test-ml test-web lint

help: ## список команд
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-22s %s\n", $$1, $$2}'

up: ## собрать и запустить сервис (http://localhost:8080)
	$(COMPOSE) up -d --build --wait

down: ## остановить сервис (данные сохраняются)
	$(COMPOSE) down

logs: ## журналы всех контейнеров
	$(COMPOSE) logs -f --tail=100

ps: ## состояние контейнеров
	$(COMPOSE) ps

smoke: ## сквозная проверка запущенного сервиса; адрес: make smoke URL=https://...
	scripts/smoke-test.sh $(URL)

backup: ## резервная копия базы в backups/
	scripts/backup-db.sh

test: test-api test-ml test-web ## все модульные тесты

test-api: ## тесты Go API
	cd services/api && go vet ./... && go test -race ./...

test-api-integration: ## тесты API с PostgreSQL (нужен TEST_DATABASE_URL)
	cd services/api && go test -tags integration -count=1 ./internal/postgres/

test-ml: ## тесты ML-сервиса (с моделью: ML_ARTIFACT_DIR=<каталог артефакта>)
	cd services/ml && uv run pytest

test-web: ## тесты фронтенда
	cd services/web && npm test

lint: ## линтеры Go и Python
	cd services/api && golangci-lint run
	cd services/ml && uv run ruff check . && uv run ruff format --check . && uv run mypy
