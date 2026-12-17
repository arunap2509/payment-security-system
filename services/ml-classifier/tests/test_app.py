from fastapi.testclient import TestClient

from app import create_app


def test_healthz():
    client = TestClient(create_app(backend="xgboost", enable_otel=False))
    resp = client.get("/healthz")
    assert resp.status_code == 200
    assert resp.json()["status"] == "ok"
    assert resp.json()["model_backend"] == "xgboost"


def test_score_scenarios_xgboost_and_lightgbm():
    for backend in ("xgboost", "lightgbm"):
        client = TestClient(create_app(backend=backend, enable_otel=False))

        # 1. Everyday Grocery POS -> < 50
        r_ok = client.post(
            "/v1/score",
            json={
                "amount_minor": 3500,
                "channel": "POS",
                "mcc": "5411",
                "swipes_10m": 1,
                "spend_1h_minor": 3500,
                "hour_of_day": 14,
            },
        )
        assert r_ok.status_code == 200
        assert r_ok.json()["risk_score"] < 50

        # 2. High-value ECOM -> 50..80 (GRAY_ZONE)
        r_gray = client.post(
            "/v1/score",
            json={
                "amount_minor": 95000,
                "channel": "ECOM",
                "mcc": "5732",
                "swipes_10m": 3,
                "spend_1h_minor": 140000,
                "hour_of_day": 23,
            },
        )
        assert r_gray.status_code == 200
        assert 50 <= r_gray.json()["risk_score"] <= 80

        # 3. Card-testing burst -> >= 81 (DECLINE)
        r_fraud = client.post(
            "/v1/score",
            json={
                "amount_minor": 1200,
                "channel": "ECOM",
                "mcc": "5999",
                "swipes_10m": 5,
                "spend_1h_minor": 22000,
                "hour_of_day": 2,
            },
        )
        assert r_fraud.status_code == 200
        assert r_fraud.json()["risk_score"] >= 81


def test_score_rejects_invalid_payload():
    client = TestClient(create_app(backend="xgboost", enable_otel=False))
    resp = client.post(
        "/v1/score",
        json={
            "amount_minor": 0,
            "channel": "POS",
            "mcc": "5411",
            "swipes_10m": 1,
            "spend_1h_minor": 100,
            "hour_of_day": 14,
        },
    )
    assert resp.status_code == 422
