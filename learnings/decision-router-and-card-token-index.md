# Decision Router & CardTokenIndex — Separation of Concerns

Concise notes on splitting `card-token-index` from `decision-router`:

- **Why Envoy Method-Level gRPC Routing (`envoy.yaml`):** Instead of putting DynamoDB SigV4/table logic inside Envoy or mixing `/v1/enroll` persistence into `decision-router`, Envoy routes `/sovereign.v1.GlobalGatewayStub/RegisterCardToken` → `card-token-index:9092` and `/sovereign.v1.GlobalGatewayStub/AuthorizeTransaction` → `decision-router:9091`.
- **Atomic Redis Lua Velocity (`redis_dynamo.go`):** A single Lua script increments `vel:cnt:<account_token>` (10m TTL), `vel:spd:<account_token>` (1h TTL), and swaps `geo:<account_token>` in one round trip—keyed by immutable `account_token` so future `card_token` key rotations (`crd_v1_` → `crd_v2_`) never split velocity history.
- **Short-Circuit Policy Before ML:** Deterministic 1ms rules (blocked MCC, velocity caps, Haversine impossible travel `> 900 km/h`) short-circuit `DECLINE` before invoking `Scorer`, saving inference latency and compute.
- **`tx_id` Idempotency Cache:** `tx:<tx_id>` caches the verdict for 10m so retries return the original decision without double-counting velocity.
