"""FastAPI fraud-scoring service backed by trained XGBoost / LightGBM models."""

from __future__ import annotations

import os
from typing import Literal

import lightgbm as lgb
import numpy as np
import xgboost as xgb
from fastapi import FastAPI
from opentelemetry import trace
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from pydantic import BaseModel, Field

from constants import (
    CHANNEL_ECOM,
    DEFAULT_MCC_TIER,
    DEFAULT_MODEL_BACKEND,
    MCC_RISK_TIER_MAP,
    MODEL_BACKEND_LIGHTGBM,
    MODEL_BACKEND_XGBOOST,
    MODEL_PATH,
    SERVICE_NAME,
    XGB_MODEL_PATH,
)


class ScoreRequest(BaseModel):
    """Inbound Zero-PII feature payload from decision-router."""

    amount_minor: int = Field(..., gt=0)
    channel: str = Field(..., min_length=1)
    mcc: str = ""
    swipes_10m: int = Field(..., ge=0)
    spend_1h_minor: int = Field(..., ge=0)
    hour_of_day: int = Field(..., ge=0, le=23)


class ScoreResponse(BaseModel):
    """Outbound risk score (0-100) returned to decision-router."""

    risk_score: int
    probability: float
    model_backend: str


class ModelScorer:
    """Loads a trained LightGBM or XGBoost artifact once and serves sub-ms predictions."""

    def __init__(self, backend: str = DEFAULT_MODEL_BACKEND) -> None:
        self.backend = backend.lower().strip()
        if self.backend == MODEL_BACKEND_LIGHTGBM:
            self._lgb = lgb.Booster(model_file=str(MODEL_PATH))
            self._xgb = None
        elif self.backend == MODEL_BACKEND_XGBOOST:
            booster = xgb.Booster()
            booster.load_model(str(XGB_MODEL_PATH))
            self._xgb = booster
            self._lgb = None
        else:
            raise ValueError(f"unsupported MODEL_BACKEND: {backend}")

    def predict(self, req: ScoreRequest) -> ScoreResponse:
        is_ecom = 1.0 if req.channel.strip().upper() == CHANNEL_ECOM else 0.0
        mcc_tier = float(MCC_RISK_TIER_MAP.get(req.mcc.strip(), DEFAULT_MCC_TIER))
        spend_1h = max(req.spend_1h_minor, 1)
        ratio = float(req.amount_minor) / float(spend_1h)

        row = np.array(
            [
                [
                    float(req.amount_minor),
                    is_ecom,
                    mcc_tier,
                    float(req.swipes_10m),
                    float(req.spend_1h_minor),
                    float(req.hour_of_day),
                    ratio,
                ]
            ],
            dtype=np.float64,
        )

        if self._xgb is not None:
            prob = float(self._xgb.inplace_predict(row)[0])
        else:
            prob = float(self._lgb.predict(row)[0])

        prob = max(0.0, min(1.0, prob))
        score = int(round(prob * 100))
        return ScoreResponse(
            risk_score=score,
            probability=round(prob, 6),
            model_backend=self.backend,
        )


def _configure_otel(app: FastAPI) -> None:
    otlp_base = os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318").rstrip("/")
    provider = TracerProvider(resource=Resource.create({"service.name": SERVICE_NAME}))
    exporter = OTLPSpanExporter(endpoint=f"{otlp_base}/v1/traces")
    provider.add_span_processor(BatchSpanProcessor(exporter))
    trace.set_tracer_provider(provider)
    FastAPIInstrumentor.instrument_app(app, tracer_provider=provider)


def create_app(
    backend: Literal["xgboost", "lightgbm"] | str | None = None,
    enable_otel: bool = True,
) -> FastAPI:
    selected_backend = backend or os.getenv("MODEL_BACKEND", DEFAULT_MODEL_BACKEND)
    scorer = ModelScorer(backend=selected_backend)

    app = FastAPI(title="Payment Security ML Classifier", version="1.0.0")
    if enable_otel:
        _configure_otel(app)

    @app.get("/healthz")
    def healthz() -> dict[str, str]:
        return {"status": "ok", "model_backend": scorer.backend}

    @app.post("/v1/score", response_model=ScoreResponse)
    def score(req: ScoreRequest) -> ScoreResponse:
        return scorer.predict(req)

    return app


app = create_app(enable_otel=os.getenv("DISABLE_OTEL", "") == "")
