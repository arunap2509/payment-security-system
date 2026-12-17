# Feature 02: Global Core Fast-Path (`global-api-gw` → `decision-router` → `redis` + `ml-classifier`)

> **Status:** Complete (Milestones 2A–2C verified end-to-end)  
> **Master Blueprint:** [docs/final-blueprint.json](../../../docs/final-blueprint.json)  
> **Phase 1 Tech Stack:** [docs/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md](../../../docs/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md)

## 1. Scope & Milestones
Feature 02 replaces the mock `gw-stub` with the real sub-500ms Zero-PII Global Core fast path:
- **2A — `global-api-gw` (Envoy Proxy, Complete):** Static `infra/envoy/envoy.yaml` (`envoyproxy/envoy:v1.40.2`) terminating TLS 1.3 mTLS on `:9090`, routing `/RegisterCardToken` → `card-token-index` (`:9092`) and `/AuthorizeTransaction` → `decision-router` (`:9091`).
- **2B — `card-token-index` + `decision-router` + `redis` (Active):**
  - `services/card-token-index`: Small Go gRPC service persisting `card_token → { account_token, home_region }` to Floci DynamoDB `CardTokenIndex` and warming Redis (`cti:<card_token>`).
  - `services/decision-router`: Single-purpose Go gRPC service for `AuthorizeTransaction`: `tx_id` idempotency → `card_token → account_token` lookup (Redis → DynamoDB) → 1ms deterministic rules + atomic Redis Lua velocity (`account_token`) → `Scorer` (`0–100`) → `APPROVE` / `GRAY_ZONE` / `DECLINE`.
  - `redis:8.6.10-alpine`: Hot token cache, rule config, velocity counters, and geo state.
- **2C — `ml-classifier` (Complete):** Python FastAPI (`:8000`, `POST /v1/score`) serving trained XGBoost (`3.4.1`) or LightGBM (`4.7.0`) artifacts (`MODEL_BACKEND=xgboost|lightgbm`) with OTel Jaeger tracing, called by `decision-router`'s persistent HTTP `Scorer` client (`50ms` timeout).

### Confirmed Packages & Images (Milestone 2B)
- **Container Image:** `redis:8.6.10-alpine`
- **Go Packages:** `github.com/redis/go-redis/v9` (`v9.24.1`), `github.com/aws/aws-sdk-go-v2/service/dynamodb`, `google.golang.org/grpc`, `go.opentelemetry.io/otel`

---

## 2. Milestone 2A Contract: `global-api-gw` (Envoy + mTLS)

### 2.1 Traffic Flow
- **Client → Envoy:** `sovereign-ingress` dials `GW_GRPC_ADDR` (default `localhost:9090`) over HTTP/2 gRPC.
- **mTLS Boundary:** When `GW_TLS_CA`, `GW_TLS_CERT`, and `GW_TLS_KEY` are configured, `sovereign-ingress` presents its regional client certificate and verifies Envoy's server certificate (`server_name` / SAN `global-api-gw` or `localhost`). When unset (unit tests / local plaintext), it falls back to insecure credentials.
- **Envoy Upstream:** Routes `sovereign.v1.GlobalGatewayStub` RPCs (`RegisterCardToken`, `AuthorizeTransaction`) to `host.docker.internal:9091` (`gw-stub`), and later to `decision-router:9090`.
- **Resilience & Observability:**
  - Route timeout: `350ms` (allowing `sovereign-ingress`'s `290ms` client deadline to govern normally while bounding orphaned streams).
  - Circuit breakers: `max_connections: 1024`, `max_pending_requests: 1024`, `max_requests: 1024`.
  - Outlier detection: `consecutive_5xx: 5`, `interval: 10s`, `base_ejection_time: 15s`.
  - OTel tracing: Envoy exports spans via OTLP gRPC (`jaeger:4317`) or HTTP (`jaeger:4318`) with `service_name: global-api-gw`.

### 2.2 Local Dev Certificates
- Generated via `make certs-dev` (`infra/scripts/gen-dev-certs.sh`) into `infra/certs/` (**gitignored**, never committed):
  - `ca.crt` / `ca.key`
  - `envoy.crt` / `envoy.key` (SAN: `DNS:global-api-gw,DNS:localhost,IP:127.0.0.1`)
  - `ingress.crt` / `ingress.key` (SAN: `DNS:sovereign-ingress,DNS:localhost`)

### 2.3 Confirmed Packages & Images
- **Proxy Container:** `envoyproxy/envoy:v1.40.2`
- **Go Packages:** Zero new external dependencies (`crypto/tls`, `crypto/x509`, `google.golang.org/grpc/credentials` already in `go.mod`).
