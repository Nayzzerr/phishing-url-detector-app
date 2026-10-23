"""Схемы запросов и ответов HTTP API."""

from __future__ import annotations

from pydantic import BaseModel, Field

from ml_service.classifier import ModelInfo, Prediction

# Предел длины совпадает с ограничением модели (phishdet.inference.MAX_URL_LENGTH)
MAX_URL_LENGTH = 2048


class PredictRequest(BaseModel):
    url: str = Field(min_length=1, max_length=MAX_URL_LENGTH, examples=["http://paypa1-login.xyz"])


class PredictResponse(BaseModel):
    url: str
    host: str
    score: float = Field(ge=0, le=1, description="вероятность фишинга")
    is_phishing: bool
    threshold: float
    model_version: str
    reasons: list[str] = Field(description="признаки, сильнее всего повлиявшие на решение")
    indicators: list[str] = Field(description="подозрительные детали полного адреса вне оценки")
    component_scores: dict[str, float]

    @classmethod
    def of(cls, prediction: Prediction) -> PredictResponse:
        return cls(
            url=prediction.url,
            host=prediction.host,
            score=prediction.score,
            is_phishing=prediction.is_phishing,
            threshold=prediction.threshold,
            model_version=prediction.model_version,
            reasons=prediction.reasons,
            indicators=prediction.indicators,
            component_scores=prediction.component_scores,
        )


class ModelInfoResponse(BaseModel):
    name: str
    version: str
    threshold: float
    operating_fpr: float
    created: str
    dataset: str
    metrics: dict[str, float]

    @classmethod
    def of(cls, info: ModelInfo) -> ModelInfoResponse:
        return cls(
            name=info.name,
            version=info.version,
            threshold=info.threshold,
            operating_fpr=info.operating_fpr,
            created=info.created,
            dataset=info.dataset,
            metrics=info.metrics,
        )


class HealthResponse(BaseModel):
    status: str


class Problem(BaseModel):
    """Описание ошибки в формате RFC 9457 (application/problem+json)."""

    type: str = "about:blank"
    title: str
    status: int
    detail: str = ""
