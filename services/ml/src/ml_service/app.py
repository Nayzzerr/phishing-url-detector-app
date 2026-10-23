"""Сборка приложения FastAPI: загрузка модели, маршруты, ошибки, журнал запросов."""

from __future__ import annotations

import logging
import time
import uuid
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager

from fastapi import FastAPI, Request, Response

from ml_service import __version__, errors
from ml_service.classifier import Classifier
from ml_service.routes import router
from ml_service.settings import Settings

log = logging.getLogger("ml_service")

ClassifierFactory = Callable[[Settings], Classifier]


def load_phishdet(settings: Settings) -> Classifier:
    # Импорт здесь: PyTorch и LightGBM нужны только при работе с настоящей моделью
    from ml_service.phishdet_adapter import PhishdetClassifier

    return PhishdetClassifier.load(settings.artifact_dir, settings.torch_threads)


def create_app(
    settings: Settings | None = None, classifier_factory: ClassifierFactory = load_phishdet
) -> FastAPI:
    settings = settings or Settings()

    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        # Модель загружается до приёма запросов; ошибка загрузки останавливает старт,
        # и оркестратор перезапускает контейнер (fail fast).
        started = time.perf_counter()
        app.state.classifier = classifier_factory(settings)
        info = app.state.classifier.info
        log.info(
            "модель загружена",
            extra={
                "model": info.name,
                "version": info.version,
                "threshold": round(info.threshold, 4),
                "load_s": round(time.perf_counter() - started, 2),
            },
        )
        yield
        app.state.classifier = None

    app = FastAPI(
        title="Phishing URL ML service",
        version=__version__,
        description="Оценка URL моделью phishdet: вероятность фишинга, вердикт и причины.",
        lifespan=lifespan,
    )
    app.state.classifier = None
    app.include_router(router)
    errors.install(app)
    app.middleware("http")(_access_log)
    return app


async def _access_log(
    request: Request, call_next: Callable[[Request], Awaitable[Response]]
) -> Response:
    """Журнал запросов с идентификатором: он приходит от API и связывает записи сервисов."""
    request_id = request.headers.get("x-request-id") or uuid.uuid4().hex
    started = time.perf_counter()
    response = await call_next(request)
    response.headers["X-Request-ID"] = request_id
    log.info(
        "запрос",
        extra={
            "request_id": request_id,
            "method": request.method,
            "path": request.url.path,
            "status": response.status_code,
            "duration_ms": round(1000 * (time.perf_counter() - started), 1),
        },
    )
    return response
