# Feature 02: Global Core Fast-Path (`global-api-gw` → `decision-router` → `redis` + `ml-classifier`)

> **Status:** In Progress (Milestone 2A: `global-api-gw` Envoy + mTLS)  
> **Master Blueprint:** [docs/final-blueprint.json](../../../docs/final-blueprint.json)  
> **Phase 1 Tech Stack:** [docs/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md](../../../docs/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md)

## 1. Scope & Milestones
Feature 02 replaces the mock `gw-stub` with the real sub-500ms Zero-PII Global Core fast path:
- **2A — `global-api-gw` (Envoy Proxy, Active):** Static `infra/envoy/envoy.yaml` (`envoyproxy/envoy:v1.40.2`) terminating mTLS on `:9090`, enforcing HTTP/2 gRPC timeouts, circuit breakers, and outlier detection, and emitting OTel spans to Jaeger v2. Initially routes to `gw-stub` (`:9091`) until `decision-router` is ready.
- **2B — `decision-router` (Go, Planned):** Stateless gRPC server resolving `card_token → account_token`, executing 1ms rules, atomic Redis velocity checks, and ML scoring.
- **2C — `redis-cluster` (Redis / Valkey, Planned):** Atomic Lua sliding-window velocity counters + in-country cumulative POS stand-in cap (`standin:<card_token>`).
- **2D — `ml-classifier` (Planned):** Stateless LightGBM/XGBoost inference (`15–25ms` P99).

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
