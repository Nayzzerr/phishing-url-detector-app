"""Проверка настоящей модели. Нужен распакованный артефакт: ML_ARTIFACT_DIR=<каталог>."""

from __future__ import annotations

import os
from pathlib import Path

import pytest

from ml_service.classifier import Classifier, InvalidURLError

pytestmark = pytest.mark.model

ARTIFACT = os.environ.get("ML_ARTIFACT_DIR")


@pytest.fixture(scope="module")
def classifier() -> Classifier:
    if not ARTIFACT:
        pytest.skip("ML_ARTIFACT_DIR не задан")
    from ml_service.phishdet_adapter import PhishdetClassifier

    return PhishdetClassifier.load(Path(ARTIFACT))


def test_obvious_phishing(classifier: Classifier) -> None:
    prediction = classifier.classify("http://paypa1-login-secure.com/verify")
    assert prediction.is_phishing
    assert prediction.host == "paypa1-login-secure.com"
    assert prediction.reasons
    assert any("http" in indicator for indicator in prediction.indicators)


def test_well_known_site(classifier: Classifier) -> None:
    prediction = classifier.classify("https://www.wikipedia.org/wiki/URL")
    assert not prediction.is_phishing
    assert prediction.host == "wikipedia.org"


def test_url_format_does_not_change_score(classifier: Classifier) -> None:
    # модель смотрит только на канонический хост
    a = classifier.classify("HTTPS://WWW.Example.com:443/a?b=c")
    b = classifier.classify("example.com")
    assert a.score == pytest.approx(b.score)


def test_unparsable_url(classifier: Classifier) -> None:
    with pytest.raises(InvalidURLError):
        classifier.classify("http://")


def test_model_info(classifier: Classifier) -> None:
    info = classifier.info
    assert info.version == "1.0.0"
    assert 0 < info.threshold < 1
    assert set(info.metrics) == {"test_pr_auc", "test_roc_auc", "external_roc_auc"}
