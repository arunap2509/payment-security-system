# Phase 1: Real-Time Fast-Path & Sovereign Foundation — Feature Index

> **Master Blueprint:** [docs/final-blueprint.json](../../../docs/final-blueprint.json)  
> **Phase 1 Tech Stack:** [docs/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md](../../../docs/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md)

This directory breaks Phase 1 into self-contained, reviewable feature specifications so work can span independent sessions and pass **Elephant-Goldfish Model (EGM)** reviews (`egm-review`).

## Feature Roadmap

| Order | Feature Spec | Components Covered | Status |
| :--- | :--- | :--- | :--- |
| **01** | [01-sovereign-ingress-flow.md](01-sovereign-ingress-flow.md) | `event-collector`, `anonymizer`, `pii-vault` (+ `infra` bootstrap) | Complete (`POST /v1/enroll`, `POST /v1/payments/authorize`, OTel Jaeger v2 verified) |
| **02** | [02-global-core-fast-path.md](02-global-core-fast-path.md) | `global-api-gw` (Envoy), `card-token-index`, `decision-router` (Go), `redis` (`8.6.10`), `ml-classifier` | In Progress (2A + 2B complete; 2C `ml-classifier` next) |
| **03** | `03-async-streaming-durability.md` *(Planned)* | `kafka-cluster` (Redpanda), `apache-flink` (2.3 SQL), `dynamodb` (3 tables) | Pending |
| **04** | `04-out-of-band-notifications.md` *(Planned)* | `global-event-bus` (EventBridge), `in-country-notif` (Floci SQS+DLQ) | Pending |

## Deferred / Next-Session Backlog (Pick Up Here)

The following architectural items were intentionally deferred from Day-0 `sovereign-ingress` until their backing infrastructure (Redis / Global Core) is built or traffic scales:

1. **Cumulative POS Stand-In Cap (`APPROVE_DEGRADED`):**
   - *Gap:* `canFailOpenPOS` is currently stateless (`amount_minor < cap_minor`), allowing repeated sub-cap swipes during an outage.
   - *Target Fix:* Add an in-country Redis atomic Lua script (`INCRBY` + `EXPIRE` on `standin:<card_token>`, fail-closed on Redis error) when Redis is introduced in Feature 02. Never use an in-memory `sync.Mutex` map (breaks across N replicas).
2. **Control Plane vs. Data Plane Binary Split:**
   - *Current:* `POST /v1/enroll` is isolated in-process via a `64`-slot `enrollSem` bulkhead.
   - *Target Fix:* Split `cmd/sovereign-ingress` into separate Control Plane (`/v1/enroll`) and Data Plane (`/v1/payments/authorize`) `cmd/` binaries/deployments so Postgres failovers or bulk enrollment spikes share zero fate with the `400ms` Data Plane SLA.
3. **Zero-Downtime HMAC Key Rotation (`crd_v1_` → `crd_v2_`):**
   - *Target Fix:* Key all downstream Redis velocity and Flink/DynamoDB history by immutable `account_token` (never `card_token`). During a bounded 2-key window (`v2` + `v1`), create a new `CardTokenIndex` item in DynamoDB (`crd_v2_ -> acct_...` alongside `crd_v1_`), update `pii_identities.card_token` in-place in Postgres, and retire `v1` after backfill/TTL.
4. **`/v1/enroll` PII Update / Conflict Handling:**
   - *Gap:* Idempotent retries on `card_token` currently return the existing `account_token` via fast-path `SELECT` without updating changed PII fields.
   - *Target Fix:* Add explicit `409 Conflict` detection on PII mismatch or a dedicated `PATCH` endpoint for customer PII updates.
