# EGM Consolidated Goldfish Review: `01-sovereign-ingress-flow.md`

> **Target Document:** [01-sovereign-ingress-flow.md](file:///Users/arunap/Project/Lab/payment-security-system/plans/features/phase-1/01-sovereign-ingress-flow.md)  
> **Semantic Split Evaluated:** `FeatureRange` (lines 1–108) | `DetailedRange` (lines 109–116)  
> **Goldfish Context Used:** [final-blueprint.json](file:///Users/arunap/Project/Lab/payment-security-system/final-blueprint.json), [PHASE_1_TECH_STACK_AND_ARCHITECTURE.md](file:///Users/arunap/Project/Lab/payment-security-system/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md) *(withheld from Stage 6)*

---

## Re-Audit Resolution: **PASS (Superseding Draft v2)**

> **Status:** All 6 Blockers, 6 Majors, and 4 Nits below were addressed in [01-sovereign-ingress-flow.md](file:///Users/arunap/Project/Lab/payment-security-system/plans/features/phase-1/01-sovereign-ingress-flow.md) (Control/Data Plane `/enroll` vs. `/authorize` split, exact `.proto` + SQL DDL, `UNIQUE(card_token)` idempotency, `400ms`/`350ms` timeout wiring, and complete Test Plan).
> * **Stage 7 Re-Audit (Feature Spec Standard):** **PASS** (`0 Blockers, 0 Majors`)
> * **Stage 9 Re-Audit (Implementation Readiness Standard):** **PASS** (`0 Blockers, 0 Majors, 0 Nits`)

---

## Initial Draft v1 Verdict: **FAIL — Needs Revision Before Implementation**

| Stage | Reviewer Lenses | Verdict | Key Summary |
| :--- | :--- | :--- | :--- |
| **Stage 5** | Zoom Out + Inventive Catalyst | **Needs Revision** | Flagged false compromise on `e3` repeat-swipe caching, premature `e2` gRPC split, and YAGNI scope creep (FX lookup, DEK RAM cache, GDPR delete). |
| **Stage 6** | Comprehension (Zero-Context) | **Needs Revision** | Found unstated `< $100` assumption, `holder_name`/`name` & `home_region` field mismatches, missing `e4` response/mTLS specs, and missing `pii-vault` read contract. |
| **Stage 7** | Design Critic + Structural + Style | **Needs Revision** | Fails `feature-spec-standard.md` (Alternatives Rule, Risks & Limits) due to Section 6 holding pen, missing Floci/Postgres outage modes, and uncalibrated Go `zeroize`/`< 1ms` claims. |
| **Stage 9** | Implementation Readiness + Codebase Details | **FAIL** | Fails `implementation-readiness-standard.md` (Zero-Decision Rule, Target Scope & File Boundary, Actionable Steps, Test Plan) due to placeholder Detailed Plan. |

---

## Prioritized Findings & Action Items

### 🔴 Blockers (Must Resolve Before Coding)

#### B1. False Compromise & Unresolved Mechanism for Repeat-Swipe `e3` Bypass
* **Sources:** Stage 5 (Zoom Out #1, Inventive Catalyst #1), Stage 6 (§2, §3), Stage 7 (Critic #1), Stage 9 (Blocker #5)
* **Location:** `L15–16`, `L46–47`, `L64`, `L85`, `L98–99`
* **Problem:** The spec labels `anonymizer` "stateless" yet proposes an in-memory LRU/Bloom filter or Redis `SETNX` cache to decide whether to write to `pii-vault`.
  * *Why Redis fails:* In `PHASE_1_TECH_STACK_AND_ARCHITECTURE.md`, Redis lives in Region 3 (across the 120ms Toxiproxy WAN link); adding a second Redis in Region 1 is unbudgeted.
  * *Why Bloom/LRU fails:* Breaks across multiple replicas, loses state on restart, and Bloom false positives would silently drop first-time PII registration.
* **Concrete Fix (Choose One):**
  1. **Segmentation (Recommended by Inventive Catalyst):** Split **Identity Enrollment** (`POST /v1/enroll`) from **Payment Authorization** (`POST /v1/payments/authorize`) at ingress (`e1`). Payment swipes never touch `pii-vault`; `anonymizer` stays 100% stateless.
  2. **Inversion (Async Idempotent Upsert):** Keep sync path (`e1 -> e2 -> e4`) blind to `pii-vault`; when optional PII fields are present, dispatch `INSERT ... ON CONFLICT (account_token) DO NOTHING` asynchronously off the critical path.

#### B2. Unresolved Ingress, Internal, and Stubbed Egress Contracts (`e1`, `e2`, `e4`)
* **Sources:** Stage 5 (Zoom Out #2), Stage 6 (§3), Stage 7 (Critic #3), Stage 9 (Blocker #3)
* **Location:** `L14`, `L23`, `L26`, `L41–53`, `L78`, `L94–95`, `L115–116`
* **Problem:**
  * `e1` says `HTTP/gRPC` with no locked protocol, endpoint, auth model, idempotency key handling, or complete request/response schema (Open Gap 1 omits `holder_name`, `phone`, `national_id`).
  * `e2` says `In-Proc/gRPC`—splitting two Region 1 Go components into separate gRPC servers adds serialization and port overhead with no Phase 1 benefit.
  * `e4` specifies `sync mTLS gRPC` but defines no `.proto` contract, local mTLS cert setup, or mock server verdict behavior.
* **Concrete Fix:**
  * Lock `e1` to HTTP/JSON (`POST /v1/payments/authorize` + `POST /v1/enroll` on `:8080`) with exact request/response schemas and idempotency rules.
  * Lock `e2` to an **in-process Go interface** inside a single `sovereign-ingress` binary.
  * Define the exact `e4` `.proto` contract, mock server responses, and whether local Phase 1 `e4` uses plain gRPC or self-signed dev mTLS.

#### B3. Unresolved Timeout Budget, Fail-Open Threshold, and Status Codes
* **Sources:** Stage 5 (Zoom Out #3, #4), Stage 6 (§3), Stage 7 (Critic #1, #2), Stage 9 (Blocker #4)
* **Location:** `L14`, `L23`, `L57–60`, `L96–97`
* **Problem:**
  * Contradicts `PHASE_1_TECH_STACK_AND_ARCHITECTURE.md`: `01-sovereign-ingress-flow.md` cites `400ms` SLA cap while the tech stack doc specifies `350ms` (`context.WithTimeout`).
  * References an unintroduced `< $100` fail-open rule and asks for a multi-currency FX conversion engine in an edge proxy (YAGNI).
  * Omits exact HTTP status codes and failure scopes (e.g., `e4` timeout vs. Floci HSM outage).
* **Concrete Fix:** Lock `context.WithTimeout(ctx, 350*time.Millisecond)` inside a `400ms` ingress cap, use a static per-currency threshold map (or USD-only for Phase 1) instead of FX conversion, and explicitly map failure modes (`400` invalid input, `503` HSM/Floci unavailable = fail-closed, `200 APPROVE_DEGRADED` on `e4` timeout `< $100`, `504`/`DECLINE` on `e4` timeout `>= $100`).

#### B4. Unresolved Floci Payment Cryptography Specification
* **Sources:** Stage 6 (§3), Stage 7 (Critic #1), Stage 9 (Blocker #6)
* **Location:** `L24`, `L61`, `L63`, `L76`, `L86`, `L100–101`
* **Problem:** Key type (`TR31_M3_ISO_9797_3_MAC_KEY` vs. `HMAC_SHA256`), MAC algorithm, whether `account_token` and `card_token` require 1 or 2 `GenerateMac` RPC calls (and what raw input derives each, e.g., `national_id` vs. `pan`/`wallet_token`), token string encoding (`tok_usr_<hex>`), and multi-card cardinality are all unspecified.
* **Concrete Fix:** Specify exact Floci `CreateKey` parameters, `GenerateMac` inputs/outputs, token prefix/encoding format, and AWS SDK v2 environment variables.

#### B5. Unresolved `pii-vault` PostgreSQL DDL & KMS Envelope Encryption
* **Sources:** Stage 5 (Zoom Out #3), Stage 6 (§3), Stage 7 (Critic #4), Stage 9 (Blocker #7)
* **Location:** `L16`, `L25`, `L66–68`, `L102–103`, `L113–114`
* **Problem:** Missing table DDL (`pii_identities`), missing AES-256-GCM ciphertext/nonce/wrapped-DEK bytea format, missing `GetByAccountToken` read method needed by Feature 04 out-of-band notifications, and YAGNI scope creep (DEK RAM caching TTL and GDPR erasure).
* **Concrete Fix:** Write exact SQL DDL for `pii_identities`, drop DEK RAM caching (call Floci KMS directly on off-path registration/lookup), defer GDPR erasure to a lifecycle feature, and define `Upsert` + `GetByAccountToken` repository interfaces (plus behavior when PII changes on re-enrollment).

#### B6. Placeholder Detailed Implementation Plan, Missing File Boundary, & Missing Test Plan
* **Sources:** Stage 6 (§1), Stage 7 (Structural), Stage 9 (Blockers #1, #2, #8)
* **Location:** `L104–116`
* **Problem:** `DetailedRange` is a 4-line placeholder with no Target Scope & File Boundary (Go module layout, exact paths), no actionable code/SQL/proto steps, and no concrete test plan.
* **Concrete Fix:** Fold all resolved decisions into Sections 3–5 (removing Section 6), then replace lines 109–116 with a complete **Target Scope & File Boundary**, phase-by-phase **Actionable Steps**, and a concrete **Test Plan** (happy path + edge/failure cases).

---

### 🟡 Majors (Important Gaps & Contradictions)

#### M1. SLA & Latency Contradictions (`< 1ms` RAM Crypto vs. `1–2ms` Floci RPC & Toxiproxy)
* **Sources:** Stage 5 (Zoom Out #4), Stage 6 (§3), Stage 7 (Critic #2), Stage 9 (Major #1)
* **Location:** `L61`, `L76`
* **Problem:** `L61` says `< 1ms RAM crypto / Floci GenerateMac call` (leftover from `final-blueprint.json`), contradicting `L76` (`~1–2ms` local RPC hop). Also omits how Shopify Toxiproxy (`120ms` WAN RTT on `e4` per `PHASE_1_TECH_STACK_AND_ARCHITECTURE.md`) fits into the `350ms`/`400ms` budget.
* **Concrete Fix:** Update `anonymizer` SLA to `~1–4ms` (1–2 `GenerateMac` local RPCs), document the `e4` Toxiproxy test budget, and note that `PHASE_1_TECH_STACK_AND_ARCHITECTURE.md` supersedes `final-blueprint.json`'s RAM-crypto subtitle.

#### M2. Missing Scalability Limits & Outage Failure Modes
* **Sources:** Stage 7 (Critic #4)
* **Location:** `L68`, `L82–87`
* **Problem:** No scalability bounds (single-container Floci throughput ceiling, Postgres `pgxpool` size) and no failure behavior when Floci `GenerateMac` or `pii-vault` is down (specifically, if `pii-vault` succeeds on 1st-time registration and `e4` fails, is the DB write kept?).
* **Concrete Fix:** Document local Floci throughput limits, `pgxpool` sizing, fail-closed on HSM outage, and idempotent retention of `pii-vault` records on downstream `e4` failure.

#### M3. Field Naming & PII Classification Mismatches
* **Sources:** Stage 6 (§3)
* **Location:** `L25`, `L62`, `L95`
* **Problem:** `L25` says `name`, `L62` says `holder_name`; `L25` lists `home_region` as citizen PII while `L62` omits it from stripped fields and `L95` implies it is forwarded in `e4` (needed by `global-event-bus` in Feature 04).
* **Concrete Fix:** Standardize on `holder_name` and explicitly classify `home_region` (e.g., `IN`, `US`, `EU`) as non-PII routing metadata forwarded on `e4`.

#### M4. Uncalibrated Go `zeroize` / `Redact` & Unspecified OTel Setup
* **Sources:** Stage 6 (§3), Stage 7 (Style #1), Stage 9 (Major #2)
* **Location:** `L27`, `L59`, `L84`, `L116`
* **Problem:** In garbage-collected Go, `zeroize` cannot scrub immutable `string`s or `net/http` buffers; `String()`/`MarshalJSON()` alone misses `slog` or `%#v` formatting. Also, OTLP endpoint (`:4318`), W3C `traceparent` propagation, and `service.name` are unspecified.
* **Concrete Fix:** Implement `RedactedString` with `String()`, `GoString()`, `MarshalJSON()`, and `slog.LogValuer`; calibrate claim to log/trace redaction rather than GC memory zeroing; specify OTel OTLP HTTP `:4318` and W3C `traceparent`.

#### M5. Unspecified `docker-compose.yml` & Floci Bootstrap Contract
* **Sources:** Stage 9 (Major #3)
* **Location:** `L86`, `L113`
* **Problem:** Missing exact container images, ports, healthchecks, Postgres credentials, and how the bootstrap script creates and passes deterministic Floci key aliases/ARNs to Go services.
* **Concrete Fix:** Define exact Compose service definitions, healthchecks, and deterministic key aliases (e.g., `alias/pii-vault-master`, `alias/payment-mac`) in Phase A.

#### M6. Non-Technical Rationale in `Alternatives Considered`
* **Sources:** Stage 7 (Critic #3, Style #2)
* **Location:** `L77`
* **Problem:** Justifying PostgreSQL because it *"contrasts relational sovereign PII storage against NoSQL DynamoDB"* is pedagogical commentary, not an engineering trade-off.
* **Concrete Fix:** Replace with concrete ACID, relational schema enforcement, connection pooling, and write-scaling trade-offs.

---

### 🟢 Nits

* **N1 (Style / Process Jargon):** Remove EGM-internal references (`"satisfy EGM's Zero-Decision Rule"`, `L92`) and standardize `$P99 < 500\text{ ms}$` (`L11`) to backticked `` `P99 < 500ms` ``. Change *"first operational flow"* (`L13`) to *"Phase 1 sovereign ingress flow"*. *(Stage 7)*
* **N2 (Structural):** Tag the ASCII diagram fenced block (`L39`) as ```` ```text ```` and remove Section 6 once open items are folded into Sections 3–5. *(Stage 7)*
* **N3 (Go Conventions):** Include a `constants.go` package in Target Scope for channels, currencies, regions, verdict codes, and OTel keys (no magic strings). *(Stage 9)*
* **N4 (Compose Profiles):** Note whether `infra/docker-compose.yml` starts only Feature 01 services by default or uses Compose profiles for later features. *(Stage 9)*

---

## Traceability Matrix

| Consolidated Item | Stage 5 (Zoom Out / Catalyst) | Stage 6 (Comprehension) | Stage 7 (Critic / Style) | Stage 9 (Impl Readiness) |
| :--- | :--- | :--- | :--- | :--- |
| **B1** (`e3` Bypass) | Zoom Out #1, Catalyst #1 | §2.3, §3 (Statefulness) | Critic #1.1 | Blocker #5 |
| **B2** (`e1`/`e2`/`e4` Contracts) | Zoom Out #2 | §2.1, §3 (mTLS, Flows) | Critic #3.1 | Blocker #3 |
| **B3** (Timeouts & Fail-Open) | Zoom Out #3, #4 | §2.2, §3 (Fail-Open) | Critic #1.2, #2.2 | Blocker #4 |
| **B4** (Payment Crypto Spec) | — | §2.4, §3 (Token Deriv) | Critic #1.3 | Blocker #6 |
| **B5** (`pii-vault` DDL & KMS) | Zoom Out #3 | §2.5, §3 (OOB Read, DEK) | Critic #4.3 | Blocker #7 |
| **B6** (Detailed Plan & Tests) | — | §1, §2.6 | Structural #1 | Blockers #1, #2, #8 |
| **M1** (Latency & Toxiproxy) | Zoom Out #4 | §3 (SLA Contradictions) | Critic #2.1, #2.3, Style #1 | Major #1 |
| **M2** (Scale & Outage Modes) | — | §3 (Vault Failure) | Critic #4.1, #4.2 | — |
| **M3** (Field Naming / `home_region`)| — | §3 (Data Model) | — | — |
| **M4** (`Redact` & OTel) | — | §3 (Go `Redact` / `trace_id`)| Style #1 | Major #2 |
| **M5** (Compose & Bootstrap) | — | — | — | Major #3 |
| **M6** (Alternatives Rationale) | — | — | Critic #3.2, Style #2 | — |

---

## Appendix: Stage 6 Verbatim Comprehension Paraphrase

### Feature Specification Paraphrase
Feature Spec 01 (`plans/features/phase-1/01-sovereign-ingress-flow.md`, Status: Draft v1 / Pre-EGM Review) defines the first operational flow inside Region 1 (the Sovereign In-Country Boundary under GDPR/DPDP/RBI, where PII never leaves national borders), covering edges `e1` (`client-pos <-> event-collector`), `e2` (`event-collector <-> anonymizer`), `e3` (`anonymizer <-> pii-vault`), and `e4` (`anonymizer <-> global-api-gw` stubbed interface).

To meet sub-second cross-border payment latency (`P99 < 500ms`) without per-swipe database I/O bottlenecks or extracting cryptographic keys into application RAM (violating PCI-DSS HSM boundaries), the spec proposes three Go components:
1. **`event-collector`** (`5–10ms` local overhead, `400ms` total ingress SLA cap): Terminates incoming HTTP/gRPC payment requests from `client-pos` (`e1`), validates structural fields, assigns/propagates `trace_id`, attaches a `context.WithTimeout` deadline, and enforces a fail-open vs. fail-closed timeout fallback policy.
2. **`anonymizer`** (`< 1ms` RAM crypto / Floci `GenerateMac` call): Stateless HSM-backed tokenization unit receiving raw PAN/PII over `e2` (in-proc or gRPC). It strips raw PII (`pan`, `holder_name`, `phone`, `national_id`), derives opaque deterministic `account_token` / `card_token` strings via Floci AWS Payment Cryptography (`GenerateMac`), checks whether `account_token` is already registered (via a TBD mechanism) so `pii-vault` writes (`e3`) occur only on first-time registration, and forwards a strictly zero-PII masked payload over sync mTLS gRPC (`e4`) to the Region 2 `global-api-gw` stub.
3. **`pii-vault`** (`2–5ms` local read/write): PostgreSQL 16 ACID store keyed by `account_token`, storing citizen PII (`name`, `phone`, `national_id`, `home_region`) encrypted with AES-256-GCM using Data Encryption Keys (DEKs) generated/decrypted via Floci KMS envelope encryption. It is invoked only on first-time registration or out-of-band notification resolution.

### Detailed Implementation Plan Paraphrase
The Detailed Implementation Plan (lines 109–116) is explicitly marked as a placeholder to be completed once the 6 Open Details in Section 6 are resolved and the Feature Spec passes EGM Stages 5–8. It outlines four high-level phases: Phase A (`infra/docker-compose.yml`, Floci key/KMS bootstrap script, Postgres DDL migration), Phase B (`pii-vault` Go repository package and KMS envelope encryption unit tests), Phase C (`anonymizer` Go service/package, Floci `GenerateMac` integration, `e4` mock gRPC server), and Phase D (`event-collector` HTTP/gRPC ingress, timeout/fail-open tests, and OTel Jaeger trace verification).
