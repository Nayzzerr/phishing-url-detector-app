from __future__ import annotations

from collections.abc import Iterator

import pytest
from fastapi.testclient import TestClient

from ml_service.app import create_app
from ml_service.classifier import InvalidURLError, ModelInfo, Prediction
from ml_service.settings import Settings


class FakeClassifier:
    """Подделка модели: фишингом считает адреса со словом «login»."""

    info = ModelInfo(
        name="fake",
        version="0.0.1",
        threshold=0.5,
        operating_fpr=0.01,
        created="2026-01-01T00:00:00Z",
        dataset="test",
        metrics={"test_pr_auc": 0.9},
    )

    def classify(self, url: str) -> Prediction:
        if "://" in url and url.split("://", 1)[1].startswith("/"):
            raise InvalidURLError("в адресе нет имени хоста")
        if url == "boom":
            raise RuntimeError("сбой внутри модели")
        phishing = "login" in url
        return Prediction(
            url=url,
            host=url.split("://")[-1].split("/")[0],
            score=0.97 if phishing else 0.03,
            is_phishing=phishing,
            threshold=0.5,
            model_version="0.0.1",
            reasons=["слова-приманки = 1"] if phishing else [],
        )


@pytest.fixture
def client() -> Iterator[TestClient]:
    app = create_app(Settings(), classifier_factory=lambda _: FakeClassifier())
    # raise_server_exceptions=False: проверяем ответ 500, а не исключение в тесте
    with TestClient(app, raise_server_exceptions=False) as test_client:
        yield test_client
