# Global API Gateway (Envoy mTLS + HTTP/2 gRPC)

Concise notes on `global-api-gw` (`infra/envoy/envoy.yaml`) and mTLS wiring in `services/sovereign-ingress`:

- **Why `envoy.extensions.upstreams.http.v3.HttpProtocolOptions` is required:** By default, Envoy clusters speak HTTP/1.1 upstream. gRPC requires HTTP/2 end-to-end, so both `global_core_upstream` and `jaeger_otlp` explicitly enable `http2_protocol_options: {}`.
- **Why `LOGICAL_DNS` for `host.docker.internal`:** When `gw-stub` runs on the macOS host (`:9091`) while Envoy runs inside Docker (`:9090`), `LOGICAL_DNS` resolves `host.docker.internal` cleanly; swapping to `decision-router:9090` inside Compose requires changing only that cluster address in `envoy.yaml`.
- **Fail-Closed mTLS in Go (`app/deps.go`):** `sovereign-ingress` enforces TLS 1.3 (`MinVersion: tls.VersionTLS13`), verifies Envoy's server SAN (`GW_TLS_SERVER_NAME=global-api-gw`), and presents its client certificate (`require_client_certificate: true` on Envoy). Partial mTLS env configuration fails closed in `Config.ValidateIngress()`.
- **Why Envoy Owns `:9090`:** `sovereign-ingress` always dials `:9090` (`global-api-gw`). `gw-stub` moves to `GW_STUB_ADDR=:9091` when running behind Envoy.
