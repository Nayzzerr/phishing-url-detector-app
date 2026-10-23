"""Маршруты HTTP API."""

from __future__ import annotations

from typing import Annotated

from fastapi import APIRouter, Depends, Request, Response, status

from ml_service.classifier import Classifier
from ml_service.schemas import (
    HealthResponse,
    ModelInfoResponse,
    PredictRequest,
    PredictResponse,
    Problem,
)

router = APIRouter()


def get_classifier(request: Request) -> Classifier:
    classifier: Classifier = request.app.state.classifier
    return classifier


ClassifierDep = Annotated[Classifier, Depends(get_classifier)]


# Обычная (не async) функция: FastAPI выполняет её в пуле потоков,
# и вычисления модели не блокируют цикл событий.
@router.post(
    "/v1/predict",
    response_model=PredictResponse,
    responses={422: {"model": Problem, "description": "адрес нельзя оценить"}},
    tags=["model"],
)
def predict(body: PredictRequest, classifier: ClassifierDep) -> PredictResponse:
    """Оценивает один URL: вероятность фишинга, вердикт по рабочему порогу и причины."""
    return PredictResponse.of(classifier.classify(body.url))


@router.get("/v1/model", response_model=ModelInfoResponse, tags=["model"])
def model_info(classifier: ClassifierDep) -> ModelInfoResponse:
    """Версия модели, рабочий порог и метрики качества из артефакта."""
    return ModelInfoResponse.of(classifier.info)


@router.get("/health/live", response_model=HealthResponse, tags=["health"])
def live() -> HealthResponse:
    """Процесс жив и отвечает."""
    return HealthResponse(status="ok")


@router.get("/health/ready", response_model=HealthResponse, tags=["health"])
def ready(request: Request, response: Response) -> HealthResponse:
    """Модель загружена и сервис готов принимать запросы."""
    if getattr(request.app.state, "classifier", None) is None:
        response.status_code = status.HTTP_503_SERVICE_UNAVAILABLE
        return HealthResponse(status="loading")
    return HealthResponse(status="ok")
