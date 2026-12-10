# Phase 1: Real-Time Fast-Path & Data Infrastructure Blueprint

> **Current Project Status:** Agent Services (Region 4: Agentic RAG) are deferred to Phase 2.  
> **Immediate Objective:** Build and benchmark the sub-500ms synchronous authorization pipeline, streaming sliding-window feature store, and sovereign privacy boundary locally with zero cloud bills.

---

## 1. Architectural Strategy & Tooling Decisions

To balance **100,000 TPS design rigor**, **senior/staff distributed systems learning ROI**, and **local developer machine physics (16 GB RAM)**, the system architecture adopts the following tool selections:

```
┌────────────────────────────────────────────────────────────────────────────────────────┐
│                              PHASE 1 CORE ARCHITECTURE                                 │
├────────────────────────────────────────────────────────────────────────────────────────┤
│ 1. Sovereign Ingress: Go Event Collector + Floci AWS Payment Cryptography              │
│ 2. Sovereign Store: PostgreSQL 16 (Relational ACID PII Vault with KMS Envelope Enc)    │
│ 3. Network Physics: Shopify Toxiproxy (Simulated 120ms Cross-Border WAN RTT)          │
│ 4. Global Core: Envoy Gateway + Go Decision Router + Pure-Go `leaves` ML (<5µs)        │
│ 5. Feature Store: Direct Redis 7 (Alpine) with 1ms Atomic Lua Sliding Counters         │
│ 6. Streaming Backbone: Redpanda (Kafka Wire Protocol, 0ms GC, Partitioned by Token)   │
│ 7. Stateful Streaming CEP: Apache Flink 2.3 (Flink SQL + Embedded RocksDB State)       │
│ 8. Durable Store: Floci DynamoDB (3 Tables: CardTokenIndex, EntityProfile, TxLog)      │
│ 9. Distributed Tracing: OpenTelemetry + Jaeger All-in-One (~45 MB RAM)                │
└────────────────────────────────────────────────────────────────────────────────────────┘
```

---

## 2. Key Technology Choices & Architectural Rationale

### A. Core Hot-Path Compute
* **Go (Golang 1.23+) for Event Collector & Decision Router:**
  * Sub-millisecond execution, lightweight goroutine concurrency, native HTTP/2 & gRPC connection pooling.
  * Strict `context.WithTimeout(ctx, 350*time.Millisecond)` deadline propagation across all downstream RPCs.
* **Pure-Go `leaves` for ML Classifier (vs. `yalue/onnxruntime_go`):**
  * `onnxruntime_go` introduces heavy CGO dependencies and cross-compilation headaches (`.so`/`.dylib` bindings).
  * `leaves` evaluates LightGBM/XGBoost decision trees natively in pure Go in **$< 5\mu\text{s}$ per inference** with zero CGO overhead and static binary compilation.
* **Direct `redis:7-alpine` (vs. Floci ElastiCache):**
  * Running Redis directly in `docker-compose.yml` eliminates the Docker-socket proxy overhead and enables immediate `redis-cli` debugging and inline Lua testing.
  * Executes atomic sliding-window velocity checks and PENDING state locks in $\approx 1\text{ ms}$.

### B. Sovereign Perimeter & Cryptography
* **Floci AWS Payment Cryptography (`GenerateMac`) for Anonymizer:**
  * Pulling a raw key out of KMS into application Go RAM violates PCI-DSS HSM Level 3/4 standards.
  * Calling Floci's native `payment-cryptography-data:GenerateMac` / `VerifyMac` enforces a true HSM boundary where the raw cryptographic key material **never enters application memory**.
* **PostgreSQL 16 for Sovereign PII Vault (vs. DynamoDB):**
  * Gives genuine relational ACID constraints for citizen identity records.
  * Demonstrates the classic fintech architecture: **Relational ACID at the sovereign border ↔ NoSQL multi-master in the global core**.

### C. Streaming, Durability & Messaging
* **Redpanda (vs. Heavy JVM Apache Kafka):**
  * 100% Kafka wire-compatible, single C++ binary, zero ZooKeeper/JVM heap, starts in $< 1\text{s}$.
  * Built-in developer console to visually inspect partition keys (`account_token`) and consumer lag.
* **Apache Flink 2.3 with Flink SQL (vs. PyFlink):**
  * Flink 2.3 is the modern stable release with native OpenTelemetry and RocksDB state backends.
  * Flink SQL provides clean tumbling/sliding windows without Python UDF serialization penalties.
* **Floci DynamoDB (3 Logical Tables vs. Premature Single-Table Overloading):**
  * `CardTokenIndex`: Fast token resolution.
  * `EntityProfile`: Aggregated historical risk baselines.
  * `TransactionLog`: Durable, immutable transaction history.
  * Isolates key-compromise boundaries cleanly before doing single-table key gymnastics.
* **Floci SQS + DLQ & EventBridge:**
  * Local emulation of asynchronous out-of-band push/SMS queues with dead-letter redrive policies and regional fan-out rules.

### D. Observability & Chaos Testing
* **Jaeger All-in-One (`jaegertracing/all-in-one`):**
  * Consumes only **~45 MB of RAM** and requires zero database configuration.
  * Go services emit OpenTelemetry (OTLP) traces to port `4318`.
  * Provides instant waterfall flamegraphs to debug sub-500ms SLA budgets down to the microsecond.
* **Shopify Toxiproxy (Cross-Border Physics Simulator):**
  * Placed between the in-country `anonymizer` and `global-api-gw`.
  * Injects **120ms of simulated WAN RTT + 15ms jitter** to verify that Go timeouts, deadline propagation, and fail-open/fail-closed policies work under real network physics.
  * *Operational Note:* Kept optional for initial local development; enabled during SLA verification and k6 load tests.

---

## 3. Local Memory Budget (16 GB Machine Physics)

By eliminating heavy duplicate JVM containers and avoiding separate PyTorch containers, the local Docker environment remains ultra-lean:

| Container / Process | Engine / Tech | Memory Footprint | Role |
| :--- | :--- | :--- | :--- |
| **`floci`** | Python / Rust | ~350 MB | Emulates DynamoDB, SQS, KMS, Payment Cryptography, S3 |
| **`redpanda`** | C++ | ~800 MB | Streaming event bus (Kafka API) |
| **`flink-jobmanager`** | JVM (Flink 2.3) | ~500 MB | Stream coordinator & DAG planner |
| **`flink-taskmanager`**| JVM (Flink 2.3) | ~500 MB | RocksDB sliding-window state accumulator |
| **`redis`** | C (Redis 7 Alpine) | ~30 MB | 1ms Lua early rules & feature store |
| **`postgres`** | C (PostgreSQL 16) | ~60 MB | Sovereign PII Vault with KMS data keys |
| **`jaeger`** | Go (All-in-One) | ~45 MB | OpenTelemetry waterfall trace collector & UI |
| **`toxiproxy`** | Go (Shopify) | ~20 MB | Network chaos & cross-border WAN simulation |
| **`go-services`** | Go Static Binaries | ~50 MB | Ingress collector, decision router, leaves ML |
| **TOTAL LOCAL RAM** | | **~2.35 GB** | **Leaves >13 GB free for macOS, Docker VM, and IDE** |

---

## 4. Phase 1 Implementation Roadmap

When resuming development, follow this sequence:

1. **Step 1: Bootstrap Foundation Environment (`docker-compose.yml`)**
   * Spin up `floci`, `redpanda`, `redis`, `postgres`, `jaeger`, and `toxiproxy`.
   * Verify all health checks pass on standard local ports.
2. **Step 2: Initialize Storage & Schemas**
   * Run an init script against Floci DynamoDB to create `CardTokenIndex`, `EntityProfile`, and `TransactionLog`.
   * Run PostgreSQL migration to create the encrypted `pii_identities` table.
   * Create SQS queues (`payment-notifications` and `payment-notifications-dlq`).
3. **Step 3: Go Ingress & Sovereign Boundary**
   * Implement `event-collector` (HTTP/gRPC ingress).
   * Implement `anonymizer` calling Floci Payment Cryptography `GenerateMac`.
4. **Step 4: Real-Time Core & Decision Router**
   * Implement Redis Lua sliding-window counter scripts.
   * Implement pure-Go `leaves` LightGBM inference runner.
   * Implement `decision-router` with context deadline propagation and parallel Kafka dispatch ("The Tee").
5. **Step 5: SLA Verification & Distributed Tracing**
   * Instrument all Go services with OpenTelemetry spans.
   * Run `k6` to verify $<30\text{ ms}$ local compute path and inspect waterfall spans in Jaeger (`http://localhost:16686`).
   * Turn on Toxiproxy to simulate 120ms cross-border WAN RTT and assert $<500\text{ ms}$ end-to-end SLA.
