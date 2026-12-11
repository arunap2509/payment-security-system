# Feature Spec 01: Sovereign In-Country Ingress Flow (`event-collector`, `anonymizer`, `pii-vault`)

> **Status:** Approved (EGM Stage 7 & Stage 9 PASS — Ready for Implementation)  
> **Blueprint Region:** Region 1 — Sovereign In-Country Boundary (`GDPR / DPDP / RBI — PII Never Leaves`)  
> **Target Edges:** `e1` (`client-pos <-> event-collector`), `e2` (`event-collector <-> anonymizer`), `e3` (`anonymizer -> pii-vault` on `/enroll` only), `e4` (`anonymizer <-> global-api-gw` stub)  
> **Tech Stack Alignment:** Supersedes `docs/final-blueprint.json` node subtitles for `anonymizer` (`< 1ms RAM Crypto` → `1–3ms Floci GenerateMac RPC`) and `pii-vault` (`Sovereign Encrypted KV` → `PostgreSQL 19 + Floci KMS`), per [docs/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md](../../../docs/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md).

---

## 1. Problem Statement

Cross-border payment systems must process card swipes and wallet taps at sub-second latency (`P99 < 500ms`) while guaranteeing that citizen Personally Identifiable Information (PII) never crosses national borders. Writing to a database on every payment swipe creates an unacceptable I/O and connection-pool bottleneck at scale, while extracting cryptographic master keys into application RAM violates PCI-DSS Hardware Security Module (HSM) boundaries.

This specification defines the **Phase 1 sovereign ingress flow** inside Region 1 using a strict **Control Plane vs. Data Plane** split:
1. **Control Plane (`POST /v1/enroll`, runs once per user/card):** Captures citizen PII, generates a random immutable `account_token` and deterministic `card_token`, encrypts PII into `pii-vault` (PostgreSQL 19 + Floci KMS), and registers `{card_token -> account_token, home_region}` (zero PII) into Region 2.
2. **Data Plane (`POST /v1/payments/authorize`, runs every swipe):** Receives only payment attributes (`card_number` or `wallet_token`, `tx_id`, `amount_minor`, `currency`, `merchant_id`, `mcc`, `geo`, `channel`—no name or phone), derives `card_token` deterministically via Floci Payment Cryptography (`GenerateMac`), and forwards the zero-PII payload over `e4` without touching `pii-vault` or any local cache.

---

## 2. Goals & Non-Goals

### Goals
* Expose `POST /v1/enroll` and `POST /v1/payments/authorize` over HTTP/1.1 + JSON (`:8080`) on `event-collector` (`e1`).
* Enforce a `400ms` total ingress SLA cap with a `350ms` `context.WithTimeout` deadline on downstream `e4` calls and deterministic fail-open/fail-closed behavior.
* Run `event-collector` and `anonymizer` as in-process Go packages inside a single `sovereign-ingress` binary (`e2`).
* Derive deterministic `card_token` identifiers via Floci AWS Payment Cryptography (`GenerateMac`, `HMAC_SHA256`) so raw key material never enters Go RAM.
* Store encrypted citizen PII (`holder_name`, `phone_e164`, `email`, `pan_last4`) in PostgreSQL 19 (`pii_identities`) using Floci KMS `GenerateDataKey` (AES-256-GCM) on `/enroll`, and expose `GetByAccountToken` for future out-of-band notifications (Feature 04).
* Provide a gRPC `.proto` contract and local stub server for `e4` (`global-api-gw`), plus OpenTelemetry OTLP traces (`localhost:4318`) to Jaeger with strict PII redaction.

### Non-Goals
* Global risk scoring, Redis Lua velocity checks, `CardTokenIndex` DynamoDB persistence, and ML classification (Feature 02; stubbed behind `e4`).
* Kafka/Redpanda and Flink streaming feature materialization (Feature 03).
* Out-of-band SMS/Push delivery via SQS+DLQ (Feature 04).
* GDPR right-to-be-forgotten / crypto-shredding erasure workflows (deferred to a dedicated data-lifecycle feature).
* Live multi-currency FX conversion APIs and Agentic RAG scrutiny (Phase 2).

---

## 3. Proposed Architecture

```text
                       Region 1 — Sovereign In-Country Boundary (sovereign-ingress binary)
┌──────────────┐  e1 (HTTP/JSON :8080)   ┌─────────────────┐  e2 (In-Proc Go)  ┌───────────────────┐
│  client-pos  │◄───────────────────────►│ event-collector │◄─────────────────►│    anonymizer     │
└──────────────┘  /enroll & /authorize   └─────────────────┘                   │ (Floci GenerateMac│
                                                                               │  ~1-3ms HSM RPC)  │
                                                                               └────┬─────────┬────┘
                                                                                    │         │
                                              e3 (/enroll only: KMS + Postgres)     │         │ e4 (gRPC :9090,
                                                  0 DB calls on /authorize          │         │ 350ms timeout,
                                                        ┌───────────────────────────┘         │ zero-PII wire)
                                                        ▼                                     ▼
                                              ┌───────────────────┐                 ┌───────────────────┐
                                              │     pii-vault     │                 │  global-api-gw    │
                                              │ (Postgres 16+KMS) │                 │  (Feature 02 Stub)│
                                              └───────────────────┘                 └───────────────────┘
```

### Component Responsibilities & SLAs
1. **`event-collector`** (`5–10ms` local overhead; `400ms` total ingress cap; `350ms` `e4` timeout)
   * Terminates HTTP/JSON requests (`POST /v1/enroll`, `POST /v1/payments/authorize`), validates required fields, and extracts/creates W3C `traceparent` spans.
   * Attaches `home_region` from regional configuration (e.g., `REGION=IN`) as non-PII routing metadata.
   * Enforces deterministic fallback on `e4` timeout/unavailability using a static per-currency fail-open table (`USD < 10000` cents, `INR < 850000` paise, `EUR < 9200` cents):
     * `400 Bad Request`: structural validation failure (fail-closed).
     * `503 Service Unavailable`: Floci HSM (`GenerateMac`) failure or `pii-vault` failure on `/enroll` (fail-closed; raw PAN never leaves Region 1).
     * `200 OK` (`verdict: "APPROVE_DEGRADED"`): `e4` timeout/unavailable when `channel == "POS"` and `amount_minor < failOpenCap[currency]`.
     * `504 Gateway Timeout` (`verdict: "DECLINE_TIMEOUT"`): `e4` timeout/unavailable when `amount_minor >= failOpenCap[currency]` or `channel == "ECOM"`.

2. **`anonymizer`** (`~1–3ms` per Floci `GenerateMac` RPC; `100ms` bounded SDK timeout)
   * Invoked in-process by `event-collector` (`e2`).
   * **On `/enroll`:** Generates random UUIDv4 `account_token` (`acct_<uuid>`), calls Floci Payment Cryptography `GenerateMac(HMAC_SHA256)` on the raw `card_number`/wallet token to produce key-versioned deterministic `card_token` (`crd_v1_<64_hex_chars>`), encrypts PII via `pii-vault`, and registers `{card_token, account_token, home_region}` over `e4` (`RegisterCardToken`).
   * **On `/authorize`:** Calls `GenerateMac(HMAC_SHA256)` on the raw `card_number`/wallet token to produce `card_token` (`crd_v1_<64_hex_chars>`), drops raw `card_number` from the outbound struct, and forwards `{tx_id, card_token, amount_minor, currency, merchant_id, mcc, geo_lat, geo_lon, channel, home_region}` over `e4` (`AuthorizeTransaction`). **Makes zero `pii-vault` calls.**

3. **`pii-vault`** (`2–5ms` local read/write; off the `/authorize` hot path)
   * PostgreSQL 19 ACID table `pii_identities` keyed by `account_token` (`PRIMARY KEY`) with a `UNIQUE` constraint on `card_token` so `/enroll` retries are strictly idempotent.
   * On `Upsert`: calls Floci KMS `GenerateDataKey(AES_256)` to get a fresh plaintext DEK + KMS-encrypted DEK, encrypts `{holder_name, phone_e164, email, pan_last4}` with AES-256-GCM, discards the plaintext DEK immediately after encryption (no RAM DEK cache), and resolves conflicts on `card_token` by returning the existing `account_token`.
   * On `GetByAccountToken` (used by Feature 04 `in-country-notif`): reads the row, calls Floci KMS `Decrypt` on `encrypted_dek`, and decrypts the PII payload.

---

## 4. Alternatives Considered

| Decision | Chosen Option | Rejected Alternative(s) | Technical Trade-Off & Rationale |
| :--- | :--- | :--- | :--- |
| **Repeat-Swipe `e3` Bypass** | **Control/Data Plane Split (`/enroll` vs. `/authorize`)** | 1) Write-through Redis cache in Region 1<br>2) In-memory Bloom filter / LRU in `anonymizer` | A Region 1 Redis cache holding raw PANs/PII pulls Redis (AOF/RDB snapshots, replicas) into PCI-DSS 4.0 CDE audit scope, wastes RAM on dormant enrolled cards, and introduces dual-write invalidation hazards. Bloom filters have false positives and break horizontal scaling. Splitting `/enroll` and `/authorize` keeps `/authorize` stateless with zero DB or cache hops. Trade-off: `client-pos` / load tests must call `/enroll` once before `/authorize`. |
| **Tokenization Crypto** | **Floci Payment Cryptography (`GenerateMac`)** | Fetching raw HMAC key from KMS into Go RAM (`crypto/hmac`) | Extracting keys into Go RAM breaks PCI-DSS HSM isolation. `GenerateMac` keeps keys inside the HSM boundary. Trade-off: adds a `~1–3ms` local RPC hop to Floci instead of pure RAM hashing. |
| **`e2` Process Boundary** | **In-process Go package interface** | Separate `anonymizer` gRPC server | Running two Go processes inside Region 1 adds protobuf serialization, socket I/O, and extra container healthchecks with no security benefit since both already reside inside the sovereign boundary. Trade-off: if independent HSM-proxy scaling is needed later, the `Tokenizer` interface can be wrapped in gRPC without changing `event-collector`. |
| **PII Vault Engine** | **PostgreSQL 19 + Floci KMS** | Floci DynamoDB | PostgreSQL provides strict relational schema constraints, transactional `ON CONFLICT` upserts, and indexed uniqueness for citizen identity records without needing secondary index duplication. Trade-off: requires connection pool sizing (`pgxpool`) and vertical/read-replica scaling for bursty enrollment traffic. |
| **`e4` Stub Transport (Flow 1)** | **Plain gRPC over Docker network** | Local self-signed mTLS cert generation in Flow 1 | Envoy Proxy (`global-api-gw`) owns mTLS termination in Feature 02. Deferring cert generation to Feature 02 avoids duplicate PKI scripts while still locking down the exact `.proto` wire contract in Flow 1. |

---

## 5. Risks, Scalability Limits & Mitigations

* **PII Leakage in Logs & Jaeger Traces:** *Risk:* Raw PAN, `holder_name`, or `phone_e164` serialized into OTel spans or `slog` output. *Mitigation:* Wrap sensitive input strings in a `RedactedString` type implementing `fmt.Stringer`, `fmt.GoStringer`, `json.Marshaler`, and `slog.LogValuer` (always returning `"[REDACTED]"`). Enforce an explicit allowlist of non-PII OTel span attributes (`tx_id`, `card_token`, `channel`, `currency`, `home_region`, `verdict`). *(Note: Go's garbage collector may retain immutable string copies in RAM; true hardware memory zeroing is out of scope for managed Go.)*
* **Floci Outage (`GenerateMac` / KMS):** *Risk:* Floci container becomes unreachable or stalls. *Mitigation:* Enforce a bounded `100ms` `context.WithTimeout` per Floci SDK call (and circuit breaker on consecutive failures), returning `503 Service Unavailable` (`{"error": "HSM_UNAVAILABLE", "verdict": "DECLINE_HSM_UNAVAILABLE"}`) on both `/enroll` and `/authorize`—raw `card_number` must never cross `e4` or fall back to unmasked egress.
* **HMAC Key Rotation (`crd_v1_<mac>`):** *Risk:* Rotating the Floci HMAC key (`K1 -> K2`) without versioning breaks historical Redis velocity keys and `CardTokenIndex` lookups. *Mitigation:* Prefix all tokens with a key version (`crd_v1_<64_hex_chars>`) so future rotations can run a dual-key (`v1` + `v2`) lookup window cleanly.
* **Replay / Duplicate `tx_id`:** *Risk:* POS network retries send the same `tx_id` twice. *Mitigation:* Require UUIDv4 `tx_id` as the sole idempotency key at `event-collector` and forward it on `AuthorizeTransactionRequest`; Feature 02 (`decision-router`) enforces the Redis `tx_id` replay window so `event-collector` stays stateless on Day 0.
* **Partial Failure on `/enroll` (`pii-vault` succeeds, `e4` fails):** *Risk:* `pii_identities` is written in Region 1, then `RegisterCardToken` over `e4` times out. *Mitigation:* Retain the `pii_identities` row and return `503` so the client retries `/enroll`; `Upsert` conflicts on `UNIQUE(card_token)` and returns the existing `account_token` idempotently without creating duplicate PII rows.
* **Local Scalability Limits:** *Limit:* A single-container Floci instance and local Postgres (`pgxpool` max 20 conns) will saturate around `500–2,000 TPS` locally. *Mitigation:* Accepted for Phase 1 functional and Toxiproxy latency verification (`120ms` simulated WAN RTT on `e4`).

---

## Detailed Implementation Plan

### Target Scope & File Boundary (Write Allowlist)

All Phase 1 Flow 1 code and infrastructure files live strictly within these paths:

* `.env.local` *(generated by bootstrap script)*
* `infra/docker-compose.yml` *(new)*
* `infra/scripts/bootstrap-floci.sh` *(new)*
* `infra/migrations/001_create_pii_identities.sql` *(new)*
* `proto/sovereign/v1/gateway.proto` *(new)*
* `services/sovereign-ingress/go.mod` *(new, Go 1.26+)*
* `services/sovereign-ingress/go.sum` *(generated)*
* `services/sovereign-ingress/gen/go/sovereign/v1/*.pb.go` *(generated via `protoc`)*
* `services/sovereign-ingress/internal/constants/constants.go` *(new)*
* `services/sovereign-ingress/internal/config/config.go` *(new)*
* `services/sovereign-ingress/internal/app/deps.go` *(new)*
* `services/sovereign-ingress/internal/redact/redact.go` *(new)*
* `services/sovereign-ingress/internal/redact/redact_test.go` *(new)*
* `services/sovereign-ingress/internal/telemetry/otel.go` *(new)*
* `services/sovereign-ingress/internal/vault/postgres.go` *(new)*
* `services/sovereign-ingress/internal/vault/postgres_test.go` *(new)*
* `services/sovereign-ingress/internal/anonymizer/hsm.go` *(new)*
* `services/sovereign-ingress/internal/anonymizer/hsm_test.go` *(new)*
* `services/sovereign-ingress/internal/collector/models.go` *(new)*
* `services/sovereign-ingress/internal/collector/router.go` *(new)*
* `services/sovereign-ingress/internal/collector/enroll.go` *(new)*
* `services/sovereign-ingress/internal/collector/enroll_test.go` *(new)*
* `services/sovereign-ingress/cmd/sovereign-ingress/main.go` *(new)*
* `services/sovereign-ingress/cmd/gw-stub/main.go` *(new)*
* `services/sovereign-ingress/cmd/migrate/main.go` *(new — `goose/v3` runner)*

---

### Phase A: Infrastructure, Bootstrap & Postgres Migration

1. **Create `infra/docker-compose.yml`:**
   * Define Flow 1 services (later features will add Redpanda/Flink/Redis under Compose profiles):
     * `floci`: image `floci/floci:2.6.0`, port `4566:4566`, env `FLOCI_SERVICES=kms,payment-cryptography,dynamodb,sqs,s3`, healthcheck `curl -f http://localhost:4566/health`.
     * `postgres`: image `postgres:19-alpine`, port `5432:5432`, env `POSTGRES_USER=sovereign`, `POSTGRES_PASSWORD=sovereign_dev`, `POSTGRES_DB=pii_vault`, named volume `pg_data:/var/lib/postgresql/data`, healthcheck `pg_isready -U sovereign -d pii_vault` *(no `/docker-entrypoint-initdb.d`; schema is managed by `goose/v3`)*.
     * `jaeger`: image `jaegertracing/jaeger:2.23.0`, ports `16686:16686` (UI), `4318:4318` (OTLP HTTP).
     * `toxiproxy`: image `ghcr.io/shopify/toxiproxy:2.13.0`, ports `8474:8474`, `9091:9091` (optional `profiles: ["chaos"]` for WAN RTT testing).
2. **Create `infra/migrations/001_create_pii_identities.sql` (Goose versioned migration):**
   ```sql
   -- +goose Up
   CREATE TABLE IF NOT EXISTS pii_identities (
       account_token VARCHAR(64) PRIMARY KEY,
       card_token    VARCHAR(128) UNIQUE NOT NULL,
       home_region   VARCHAR(8)  NOT NULL,
       kms_key_id    VARCHAR(128) NOT NULL,
       encrypted_dek BYTEA       NOT NULL,
       nonce         BYTEA       NOT NULL,
       ciphertext    BYTEA       NOT NULL,
       created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
       updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
   );

   -- +goose Down
   DROP TABLE IF EXISTS pii_identities;
   ```
3. **Create `infra/scripts/bootstrap-floci.sh`:**
   * Wait for `http://localhost:4566/health`, then idempotently create:
     * KMS key with alias `alias/pii-vault-master` (`SYMMETRIC_DEFAULT`).
     * Payment Cryptography key with `KeyAlgorithm=HMAC_SHA256`, `KeyUsage=TR31_M7_HMAC_KEY`, alias `alias/payment-mac-key`.
   * Write `KMS_KEY_ALIAS=alias/pii-vault-master` and `PAYMENT_CRYPTO_KEY_ARN=<resolved_arn>` to repo-root `.env.local`.
4. **Verify Phase A:** `docker compose -f infra/docker-compose.yml up -d && ./infra/scripts/bootstrap-floci.sh`.

---

### Phase B: Shared Constants, Redaction, OTel & `pii-vault` Package

1. **Create `internal/constants/constants.go`:**
   * Centralize all recurring constants: `ChannelPOS = "POS"`, `ChannelECOM = "ECOM"`, `VerdictApprove = "APPROVE"`, `VerdictApproveDegraded = "APPROVE_DEGRADED"`, `VerdictDeclineTimeout = "DECLINE_TIMEOUT"`, `VerdictDeclineHSMUnavailable = "DECLINE_HSM_UNAVAILABLE"`, `ErrHSMUnavailable = "HSM_UNAVAILABLE"`, `TokenPrefixAccount = "acct_"`, `TokenPrefixCardV1 = "crd_v1_"`, `DefaultFlociTimeout = 100 * time.Millisecond`, `DefaultDownstreamTimeout = 290 * time.Millisecond`, `IngressSLACap = 400 * time.Millisecond`, and `FailOpenCapsMinor = map[string]int64{"USD": 10000, "INR": 850000, "EUR": 9200}`.
2. **Create `internal/redact/redact.go`:**
   * Define `type RedactedString string` implementing `String()`, `GoString()`, `MarshalJSON()`, and `slog.LogValuer` (all returning `"[REDACTED]"`), plus `Expose() string` for intentional crypto/vault use only.
3. **Create `internal/telemetry/otel.go`:**
   * Configure OpenTelemetry `sdktrace.TracerProvider` with `otlptracehttp` pointing to `OTEL_EXPORTER_OTLP_ENDPOINT` (`localhost:4318`), `service.name = "sovereign-ingress"`, and W3C `TraceContext` propagator.
4. **Create `internal/vault/postgres.go`:**
   * Configure `pgxpool` (`MaxConns: 20`, `MinConns: 2`).
   * Implement `Repository` interface:
     * `Upsert(ctx context.Context, rec IdentityInput) (string, error)`: first runs `SELECT account_token FROM pii_identities WHERE card_token = $1`—if found, returns the existing `account_token` immediately without burning a Floci KMS `GenerateDataKey` call (`pii_blob` is immutable per `card_token` in Flow 1). Otherwise calls Floci KMS `GenerateDataKey(KeyId: kmsKeyAlias, KeySpec: AES_256)`, encrypts JSON `{holder_name, phone_e164, email, pan_last4}` using `crypto/cipher.NewGCM` (12-byte random nonce), and executes `INSERT INTO pii_identities (...) VALUES (...) ON CONFLICT (card_token) DO NOTHING RETURNING account_token`.
     * `GetByAccountToken(ctx context.Context, accountToken string) (*IdentityOutput, error)`: fetches row, calls Floci KMS `Decrypt(CiphertextBlob: encrypted_dek)`, decrypts AES-256-GCM `ciphertext`.

---

### Phase C: Protobuf Contract, `anonymizer`, & `e4` Stub Server

1. **Create `proto/sovereign/v1/gateway.proto` & generate Go code:**
   * `option go_package = "github.com/arunap/payment-security-system/services/sovereign-ingress/gen/go/sovereign/v1;sovereignv1";`
   * `service GlobalGatewayStub`:
     * `rpc RegisterCardToken(RegisterCardTokenRequest) returns (RegisterCardTokenResponse)`
       * `RegisterCardTokenRequest`: `string card_token = 1; string account_token = 2; string home_region = 3;`
       * `RegisterCardTokenResponse`: `bool registered = 1; string status = 2;`
     * `rpc AuthorizeTransaction(AuthorizeTransactionRequest) returns (AuthorizeTransactionResponse)`
       * `AuthorizeTransactionRequest`: `string tx_id = 1; string card_token = 2; int64 amount_minor = 3; string currency = 4; string merchant_id = 5; string mcc = 6; double geo_lat = 7; double geo_lon = 8; string channel = 9; string home_region = 10;`
       * `AuthorizeTransactionResponse`: `string verdict = 1; int32 risk_score = 2;`
2. **Create `internal/anonymizer/hsm.go`:**
   * Define `type Tokenizer interface { TokenizeCard(ctx context.Context, rawCardNumber string) (string, error) }`.
   * Implement `FlociHSMTokenizer` using `aws-sdk-go-v2/service/paymentcryptographydata`: enforces a `100ms` bounded `context.WithTimeout`, calls `GenerateMac` with `KeyIdentifier: keyARN`, `MacAlgorithm: HMAC`, `MessageData: hex.EncodeToString([]byte(rawCardNumber))`, and returns `constants.TokenPrefixCardV1 + strings.ToLower(out.Mac)`.
3. **Create `cmd/gw-stub/main.go`:**
   * Standalone gRPC server on `:9090` implementing `GlobalGatewayStub`: stores `{card_token -> account_token}` in an in-memory sync map, supports configurable artificial delay via `STUB_DELAY_MS` header/env for timeout testing, and returns `APPROVE` with `risk_score: 90`.

---

### Phase D: `event-collector` HTTP Ingress & Entrypoint

1. **Create `internal/collector/handler.go`:**
   * **`POST /v1/enroll`**:
     * Parses `{holder_name, phone_e164, email, fcm_device_token, card_number, home_region}` (using `RedactedString` for PII; `fcm_device_token` optional).
     * Validates `holder_name`, `phone_e164`, `email` non-empty, and `card_number` is digits-only with `12 <= len(card_number) <= 19` (guaranteeing `pan_last4` slice safety). `home_region` is optional in JSON; if empty, falls back to regional `REGION` env var (default `"IN"`). Invalid input → `400 Bad Request`.
     * Generates candidate `account_token = "acct_" + uuid.NewString()`.
     * Calls `anonymizer.TokenizeCard(ctx, card_number.Expose())` → `card_token` (`crd_v1_...`). On Floci error → `503 Service Unavailable` (`{"error": "HSM_UNAVAILABLE", "verdict": "DECLINE_HSM_UNAVAILABLE"}`).
     * Calls `vault.Upsert(...)` (extracting `pan_last4` and optional `fcm_device_token`) and receives the canonical `account_token` (preserving the existing token on `card_token` conflict). On error → `503 Service Unavailable`.
     * Calls `e4Client.RegisterCardToken(...)` with `350ms` timeout. On error, retains Postgres row and returns `503 Service Unavailable`.
     * Returns `201 Created` `{account_token, card_token, status: "ENROLLED"}`.
   * **`POST /v1/payments/authorize`**:
     * Parses `{tx_id, card_number, wallet_token, amount_minor, currency, merchant_id, mcc, geo_lat, geo_lon, channel}` (validates `tx_id` is non-empty UUIDv4—the sole idempotency key forwarded to `e4`—either `card_number` or `wallet_token` is non-empty, `merchant_id` non-empty, `amount_minor > 0`, valid `channel`). Attaches `home_region` from `REGION` env var. Invalid → `400 Bad Request`.
     * Calls `anonymizer.TokenizeCard(ctx, rawIdentifier)` → `card_token`. On Floci error/timeout → `503 Service Unavailable` (`{"error": "HSM_UNAVAILABLE", "verdict": "DECLINE_HSM_UNAVAILABLE"}`).
     * Creates child context `ctx, cancel := context.WithTimeout(r.Context(), constants.DefaultDownstreamTimeout)` (`290ms`, inheriting the remaining parent `400ms` `IngressSLACap` deadline so `100ms` Floci + `290ms` `e4` never exceeds `400ms`) and calls `e4Client.AuthorizeTransaction(...)`.
     * If `e4` succeeds → returns `200 OK` `{tx_id, card_token, verdict}`.
     * If `e4` times out (`DeadlineExceeded` / `Unavailable`):
       * If `channel == "POS"` and `amount_minor < FailOpenCapsMinor[currency]` → returns `200 OK` `{tx_id, card_token, verdict: "APPROVE_DEGRADED"}`.
       * Otherwise → returns `504 Gateway Timeout` `{tx_id, card_token, verdict: "DECLINE_TIMEOUT"}`.
2. **Create `cmd/sovereign-ingress/main.go` & `cmd/migrate/main.go`:**
   * `cmd/migrate/main.go`: runs `pressly/goose/v3` (`Up`/`Down`/`Status`) against `DATABASE_URL` using `infra/migrations/`.
   * `cmd/sovereign-ingress/main.go` reads env vars (`HTTP_ADDR=":8080"`, `GW_GRPC_ADDR="localhost:9090"`, `DATABASE_URL="postgres://sovereign:sovereign_dev@localhost:5432/pii_vault?sslmode=disable"`, `REGION="IN"`, `FLOCI_ENDPOINT="http://localhost:4566"`, `KMS_KEY_ALIAS="alias/pii-vault-master"`, `PAYMENT_CRYPTO_KEY_ARN`, `OTEL_EXPORTER_OTLP_ENDPOINT="http://localhost:4318"`).
   * Wires OTel, Floci AWS SDK clients, `pgxpool`, `gw-stub` gRPC client, and a `go-chi/chi/v5` HTTP router (`:8080`) wrapped with a top-level `constants.IngressSLACap` (`400ms`) request timeout middleware.

---

### Test Plan

1. **Unit Tests (`go test ./...`):**
   * `redact_test.go`: Assert `fmt.Sprintf("%v", pii)`, `fmt.Sprintf("%#v", pii)`, `json.Marshal(pii)`, and `slog` output all emit `"[REDACTED]"` and never contain raw PAN/phone strings.
   * `handler_test.go` (using mocked `Tokenizer`, `Vault`, and `GatewayClient`):
     * `/v1/enroll`: Valid payload returns `201 Created`; short/non-digit `pan` or missing PII returns `400`; `Tokenizer`/`Vault`/`e4` error returns `503`; retry with same `pan` returns the same canonical `account_token`.
     * `/v1/payments/authorize`: Valid payload returns `200 APPROVE` and **0 calls** to `Vault`.
     * Invalid `/authorize` payload (missing `pan` and `wallet_token`, negative amount) returns `400`.
     * `Tokenizer` (HSM) failure returns `503` and **0 calls** to `GatewayClient`.
     * `e4` timeout with `POS` + `amount_minor = 5000` (`$50 USD`) returns `200 APPROVE_DEGRADED`.
     * `e4` timeout with `POS` + `amount_minor = 15000` (`$150 USD`) or `ECOM` returns `504 DECLINE_TIMEOUT`.
2. **Integration Tests (against live Docker `floci` + `postgres` + `jaeger`):**
   * `hsm_test.go`: Call `FlociHSMTokenizer.TokenizeCard` twice with the same PAN; assert identical deterministic `crd_...` output.
   * `postgres_test.go`: Call `vault.Upsert` then `vault.GetByAccountToken`; assert decrypted PII matches input, and raw `ciphertext` in Postgres does not contain plaintext phone/name.
   * **End-to-End Trace & Latency Test:** Start `gw-stub` and `sovereign-ingress`, run `POST /v1/enroll` → `201`, then `POST /v1/payments/authorize` → `200`, and verify in Jaeger (`http://localhost:16686/api/traces?service=sovereign-ingress`) that a trace exists with child spans (`anonymizer.GenerateMac`, `gw.AuthorizeTransaction`) and zero PII attributes.
   * **Timeout Chaos Test:** Set `gw-stub` `STUB_DELAY_MS=450` (simulating >350ms WAN stall) and verify `< $100` POS returns `200 APPROVE_DEGRADED` while `>= $100` returns `504 DECLINE_TIMEOUT`.

---

## Backlog (Deferred)

* **Canonical Log Lines (`CanonicalEvent` middleware):** Single `slog` JSON summary line per request (`hsm_ms`, `e4_ms`, `total_ms`, `db_calls`, `verdict`, `fail_open`) deferred until needed for `k6`/log triage.
