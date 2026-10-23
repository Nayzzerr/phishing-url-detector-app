from __future__ import annotations

import pytest
from fastapi.testclient import TestClient


def test_predict_phishing(client: TestClient) -> None:
    response = client.post("/v1/predict", json={"url": "http://bank-login.example/verify"})
    assert response.status_code == 200
    body = response.json()
    assert body["is_phishing"] is True
    assert body["host"] == "bank-login.example"
    assert body["reasons"] == ["слова-приманки = 1"]
    assert 0 <= body["score"] <= 1


def test_predict_legitimate(client: TestClient) -> None:
    body = client.post("/v1/predict", json={"url": "https://wikipedia.org"}).json()
    assert body["is_phishing"] is False


def test_request_id_is_propagated(client: TestClient) -> None:
    response = client.post(
        "/v1/predict", json={"url": "https://wikipedia.org"}, headers={"X-Request-ID": "abc"}
    )
    assert response.headers["X-Request-ID"] == "abc"


def test_unparsable_url_is_problem_422(client: TestClient) -> None:
    response = client.post("/v1/predict", json={"url": "http:///nohost"})
    assert response.status_code == 422
    assert response.headers["content-type"] == "application/problem+json"
    assert response.json()["detail"] == "в адресе нет имени хоста"


@pytest.mark.parametrize(
    "payload",
    [{}, {"url": ""}, {"url": "x" * 2049}, {"url": 42}, {"link": "http://a.b"}],
)
def test_invalid_body_is_problem_422(client: TestClient, payload: object) -> None:
    response = client.post("/v1/predict", json=payload)
    assert response.status_code == 422
    assert response.json()["title"] == "Некорректный запрос"


def test_internal_error_does_not_leak_details(client: TestClient) -> None:
    response = client.post("/v1/predict", json={"url": "boom"})
    assert response.status_code == 500
    assert "сбой" not in response.text
    assert response.json()["title"] == "Внутренняя ошибка сервиса"


def test_unknown_route_is_problem_404(client: TestClient) -> None:
    response = client.get("/nope")
    assert response.status_code == 404
    assert response.headers["content-type"] == "application/problem+json"


def test_model_info(client: TestClient) -> None:
    body = client.get("/v1/model").json()
    assert body["version"] == "0.0.1"
    assert body["metrics"] == {"test_pr_auc": 0.9}


def test_health(client: TestClient) -> None:
    assert client.get("/health/live").json() == {"status": "ok"}
    assert client.get("/health/ready").json() == {"status": "ok"}
