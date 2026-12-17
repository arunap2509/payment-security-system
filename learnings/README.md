# Learnings

Short, high-signal notes on architectural concepts and deep-dive topics discovered during implementation. Keep entries concise—no raw dumps or bloat.

* [Postgres 19 & Floci Payment Cryptography](postgres-19-and-floci-hsm.md) — Volume mount changes in PG 19 and TR-31 HMAC key specs in Floci.
* [Sovereign Ingress Hardening](sovereign-ingress-hardening.md) — PII redaction, AES-GCM AAD, ASCII validation, consumer interfaces, HTTP/shutdown safety, and bulkheads.
* [Global API Gateway (Envoy mTLS)](envoy-grpc-mtls-gateway.md) — Static Envoy v3 HTTP/2 gRPC routing, mTLS termination, circuit breakers, and Jaeger OTLP tracing.
* [Decision Router & CardTokenIndex](decision-router-and-card-token-index.md) — Envoy method-level routing, atomic Redis Lua velocity, 1ms rules, and Scorer boundary.
* [ML Classifier (GBDT + FastAPI)](ml-classifier-gbdt-and-fastapi.md) — LightGBM vs. XGBoost (`min_child_weight` Hessian gotcha), PR-AUC evaluation, and Go-to-Python OTel propagation.
