# Сервис выявления фишинговых URL

[![CI](https://github.com/Nayzzerr/phishing-url-detector-app/actions/workflows/ci.yml/badge.svg)](https://github.com/Nayzzerr/phishing-url-detector-app/actions/workflows/ci.yml)

Веб-сервис, который оценивает интернет-адрес моделью машинного обучения и подсказывает,
похож ли он на фишинговый. Сайт по ссылке при этом не открывается: модель анализирует только
текст адреса. Курсовая работа по дисциплине «Облачные инфраструктуры и сервисы» (СПбПУ, 2026);
модель — из курсовой по «Машинному обучению»:
[Nayzzerr/phishing-url-detector](https://github.com/Nayzzerr/phishing-url-detector).

## Архитектура

```mermaid
flowchart LR
    user([Браузер]) -- HTTPS --> web
    subgraph host[Облачная ВМ · Docker Compose]
        web["web<br/>Caddy: TLS, статика, прокси"]
        api["api<br/>Go: REST API"]
        ml["ml<br/>Python: модель phishdet"]
        db[("db<br/>PostgreSQL 18")]
        web -- "/api/*" --> api
        api -- HTTP --> ml
        api -- SQL --> db
    end
```

| Компонент | Технологии | Ответственность |
|---|---|---|
| `web` | Caddy 2, HTML/CSS/JS | Интерфейс; HTTPS с автоматическим сертификатом Let's Encrypt; заголовки безопасности; прокси `/api/*` |
| `api` | Go 1.27, pgx, goose | REST API: проверка ввода, вызов модели, история, ограничение частоты запросов, миграции БД |
| `ml` | Python 3.12, FastAPI, PyTorch | Загрузка модели при старте и оценка адреса: вероятность, вердикт, причины решения |
| `db` | PostgreSQL 18 | История проверок (только имя хоста — без пути и параметров адреса) |

Наружу открыт только `web` (порты 80/443). `ml` и `db` находятся во внутренней сети без выхода
в интернет. Каждый сервис — отдельный образ: собирается, тестируется и масштабируется независимо.

## Быстрый старт

Нужен Docker с Compose v2.

```bash
cp .env.example .env        # и задайте POSTGRES_PASSWORD
docker compose up -d --build --wait
scripts/smoke-test.sh       # сквозная проверка
```

Сервис откроется на <http://localhost:8080>. Первая сборка скачивает PyTorch и модель
(около 1 ГБ), последующие используют кеш.

Развёртывание на облачной виртуальной машине с HTTPS — [docs/deployment.md](docs/deployment.md).

## API

Описание — [services/api/openapi.yaml](services/api/openapi.yaml) (OpenAPI 3.1).

```bash
curl -X POST http://localhost:8080/api/v1/checks \
     -H 'Content-Type: application/json' \
     -d '{"url": "http://paypa1-login-secure.com/verify"}'
```

```json
{
  "id": "019a1b2c-…",
  "host": "paypa1-login-secure.com",
  "score": 0.998,
  "is_phishing": true,
  "threshold": 0.703,
  "model_version": "1.0.0",
  "reasons": ["слова-приманки (login, secure, verify…) = 2", "…"],
  "indicators": ["слова-приманки в пути: verify", "соединение без шифрования (http)"],
  "created_at": "2026-10-23T12:00:00Z"
}
```

| Метод и путь | Назначение |
|---|---|
| `POST /api/v1/checks` | проверить адрес |
| `GET /api/v1/checks?limit=20` | последние проверки |
| `GET /api/v1/checks/{id}` | проверка по идентификатору |
| `GET /api/v1/stats` | сводка по истории |
| `GET /api/v1/model` | версия модели, порог, метрики |

Ошибки — в формате RFC 9457 (`application/problem+json`) с полем `request_id`: по нему запрос
находится в журналах всех сервисов.

## Структура репозитория

```
services/
├── api/                 REST API (Go)
│   ├── cmd/api/         точка входа: сборка зависимостей, плавная остановка
│   ├── internal/
│   │   ├── checks/      предметная область: сценарии и интерфейсы (порты)
│   │   ├── httpapi/     маршруты, обработчики, middleware, формат ошибок
│   │   ├── mlclient/    клиент ML-сервиса (таймауты, повторы)
│   │   ├── postgres/    репозиторий и миграции
│   │   ├── ratelimit/   ограничение частоты запросов
│   │   ├── config/      настройки из окружения
│   │   └── requestid/   сквозной идентификатор запроса
│   └── openapi.yaml
├── ml/                  ML-сервис (Python, FastAPI, uv)
│   ├── src/ml_service/  приложение, протокол Classifier и адаптер модели phishdet
│   └── tests/
└── web/                 интерфейс (статические файлы) и конфигурация Caddy
    ├── site/
    └── tests/
compose.yaml             запуск всех сервисов
docs/deployment.md       развёртывание в облаке
scripts/                 сквозная проверка и резервное копирование
.github/workflows/ci.yml линтеры, тесты, сборка и сквозная проверка
```

## Разработка и тесты

| Сервис | Тесты | Линтеры |
|---|---|---|
| api | `go test -race ./...`; с БД: `TEST_DATABASE_URL=… go test -tags integration ./internal/postgres/` | `golangci-lint run` |
| ml | `uv run pytest`; с настоящей моделью: `ML_ARTIFACT_DIR=<каталог> uv run pytest` | `uv run ruff check .`, `uv run mypy` |
| web | `npm test` (встроенный `node --test`) | — |

Те же команды собраны в [Makefile](Makefile) (`make help`). CI запускает их на каждый push, затем
поднимает весь сервис в Docker Compose и проходит [сквозную проверку](scripts/smoke-test.sh).

## Надёжность и безопасность

- **Ввод:** длина адреса до 2048 символов, тело запроса до 16 КБ, неизвестные поля JSON отклоняются.
- **Ошибки:** паника обработчика превращается в ответ 500, внутренние подробности наружу не уходят;
  при недоступной базе пользователь всё равно получает вердикт.
- **Нагрузка:** ограничение частоты запросов на IP-адрес, таймауты HTTP-сервера и клиента ML,
  повтор запроса к ML при временных сбоях, лимиты памяти контейнеров.
- **Изоляция:** контейнеры без root (кроме PostgreSQL и Caddy, у которых сняты лишние права),
  файловые системы только для чтения, внутренняя сеть без выхода в интернет.
- **Данные:** полный URL не сохраняется; запросы к БД параметризованы; пароль — только в `.env`.
- **Целостность модели:** архив проверяется по sha256 при сборке образа.

## Как расширять

- Новый маршрут API — метод обработчика и строка в `httpapi.New`; новый источник данных —
  реализация интерфейса из `internal/checks`.
- Новая версия модели — аргументы сборки `MODEL_URL` и `MODEL_SHA256` в `services/ml/Dockerfile`.
- Новый сервис — каталог `services/<имя>` со своим Dockerfile и запись в `compose.yaml`.
  Следующим компонентом запланирован мониторинг (Prometheus + Grafana): метрики API и ML-сервиса,
  доля «фишинговых» вердиктов как сигнал изменения входного потока.

## Лицензия

MIT. Модель обучена на наборе PhiUSIIL (CC BY 4.0).
