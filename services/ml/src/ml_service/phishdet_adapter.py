"""Адаптер модели phishdet к протоколу ``Classifier``.

Модуль импортирует PyTorch и LightGBM, поэтому загружается только при старте
сервиса с настоящей моделью.
"""

from __future__ import annotations

from pathlib import Path
from typing import Any

import torch
from phishdet import Predictor
from phishdet.inference import URLParseError

from ml_service.classifier import InvalidURLError, ModelInfo, Prediction

# Метрики из artifact.json, которые показываются пользователю
_PUBLIC_METRICS = ("test_pr_auc", "test_roc_auc", "external_roc_auc")


class PhishdetClassifier:
    """Загруженный артефакт модели с рабочим порогом."""

    def __init__(self, predictor: Predictor) -> None:
        self._predictor = predictor
        self._info = _model_info(predictor)

    @classmethod
    def load(cls, artifact_dir: Path, torch_threads: int = 1) -> PhishdetClassifier:
        if not (artifact_dir / "artifact.json").is_file():
            raise FileNotFoundError(f"артефакт модели не найден: нет {artifact_dir}/artifact.json")
        torch.set_num_threads(torch_threads)
        return cls(Predictor.from_artifact(artifact_dir))

    @property
    def info(self) -> ModelInfo:
        return self._info

    def classify(self, url: str) -> Prediction:
        try:
            verdict = self._predictor.predict(url)
        except URLParseError as error:
            raise InvalidURLError(str(error)) from error
        return Prediction(
            url=verdict.url,
            host=verdict.host,
            score=verdict.score,
            is_phishing=verdict.is_phishing,
            threshold=verdict.threshold,
            model_version=verdict.model_version,
            reasons=list(verdict.reasons),
            indicators=list(verdict.url_indicators),
            component_scores=dict(verdict.component_scores),
        )


def _model_info(predictor: Predictor) -> ModelInfo:
    meta = predictor.meta
    metrics: dict[str, Any] = meta.metrics
    return ModelInfo(
        name=meta.name,
        version=meta.version,
        threshold=meta.threshold,
        operating_fpr=meta.operating_fpr,
        created=meta.created,
        dataset=str(meta.dataset.get("citation", "")),
        metrics={key: float(metrics[key]) for key in _PUBLIC_METRICS if key in metrics},
    )
