"""Контракт классификатора, от которого зависит HTTP-слой.

HTTP-слой не знает о phishdet и PyTorch: он работает с протоколом ``Classifier``.
Настоящая модель подключается адаптером ``phishdet_adapter``, в тестах — подделкой.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Protocol


class InvalidURLError(ValueError):
    """Из строки не удалось выделить имя хоста: адрес нельзя оценить."""


@dataclass(frozen=True, slots=True)
class Prediction:
    """Оценка одного URL."""

    url: str
    host: str
    score: float
    is_phishing: bool
    threshold: float
    model_version: str
    reasons: list[str] = field(default_factory=list)
    indicators: list[str] = field(default_factory=list)
    component_scores: dict[str, float] = field(default_factory=dict)


@dataclass(frozen=True, slots=True)
class ModelInfo:
    """Сведения о загруженной версии модели."""

    name: str
    version: str
    threshold: float
    operating_fpr: float
    created: str
    dataset: str
    metrics: dict[str, float] = field(default_factory=dict)


class Classifier(Protocol):
    @property
    def info(self) -> ModelInfo: ...

    def classify(self, url: str) -> Prediction:
        """Оценивает URL; при нераспознаваемом адресе вызывает ``InvalidURLError``."""
        ...
