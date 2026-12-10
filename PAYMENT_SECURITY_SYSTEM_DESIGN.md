# Real-Time Global Payment Security System — Complete End-to-End Blueprint (Phase 1 + Phase 2)

> **Interactive Architecture Diagram:** [architecture-diagram.html](file:///Users/arunap/Project/Lab/payment-security-system/architecture-diagram.html)  
> **Definitive Blueprint Specification:** [final-blueprint.json](file:///Users/arunap/Project/Lab/payment-security-system/final-blueprint.json)  
> **Key SLAs:** `99%+ <500ms Sync` | `<1% 10-15s Agentic RAG` | `Zero-PII Global Core`

---

## 1. Executive Summary & Core Architectural Problem

The objective of this system is to **eliminate false payment declines without increasing fraud losses** at a global scale of **100,000 Transactions Per Second (TPS)**, while strictly observing sovereign privacy regulations (**GDPR, India DPDP, RBI Data Localization**).

```
┌──────────────────────────────────────────────────────────────────────────────────┐
│                   Core Architectural Dilemma: Recall vs. Friction                │
├─────────────────────────────────────────┬────────────────────────────────────────┤
│ High Recall (Catch All Fraud)           │ Low Latency & Minimal Friction         │
├─────────────────────────────────────────┼────────────────────────────────────────┤
│ • Deep multi-hop behavioral reasoning   │ • Instant checkout experience (<500ms) │
│ • Historical multi-year vector indexing │ • Sub-30ms P99 compute path            │
│ • Cross-border travel intent context    │ • 100,000 TPS line rate                │
│ • Higher compute & audit latency        │ • Zero checkout abandonment            │
└─────────────────────────────────────────┴────────────────────────────────────────┘
```

### The Dual-Tier Solution: Fast-Path vs. Gray-Zone Agentic RAG
The architecture strictly decouples payment traffic into two distinct execution tiers:
1. **Tier 1: Synchronous Fast-Path ($>99\%$ of traffic, $P99 < 500\text{ ms}$, compute $< 30\text{ ms}$):**
   * Immediate deterministic approval (risk score $>80$) or outright block (risk score $<50$).
   * Driven by an in-memory Redis velocity engine and a stateless ONNX ML Classifier over pre-warmed multiplexed gRPC tunnels.
2. **Tier 2: Autonomous Agentic RAG Scrutiny ($<1\%$ of traffic, $10\text{--}15\text{ s}$ bounded audit SLA):**
   * Ambiguous anomalies (risk scores $50\text{--}80$) enter a bounded `PROCESSING` state.
   * A multi-agent cluster performs sub-query decomposition, hybrid semantic retrieval, cross-encoder re-ranking, cited LLM deduction, bounded reflection ($\le 2$ retries), and deterministic rule enforcement.

---

## 2. Global Architecture: 4 Regions & 24 Nodes

```mermaid
flowchart TD
    subgraph Region1["Region 1: Sovereign In-Country Boundary (PII Never Leaves)"]
        Client["Client / POS / Wallet\n(Physical Card / Wallet Token)"]
        Collector["Event Collector\n(Regional Edge Ingress)"]
        Anon["Anonymizer Unit (HSM)\n(Stateless HMAC-SHA256 in RAM)"]
        Vault[("PII HV Vault\n(Encrypted KV Map)")]
        Notif["In-Country Notif\n(SQS + DLQ Workers)"]
    end

    subgraph Region2["Region 2: Global Real-Time Core (99%+ Sync <500ms + Async Streaming)"]
        GW["Global API Gateway\n(mTLS gRPC Bridge)"]
        Router{"Decision Router\n(1ms Rules ➔ ML ➔ Route)"}
        ML["ML Classifier\n(Stateless ONNX P99 <25ms)"]
        Kafka["Kafka Cluster\n(Keyed by account_token)"]
        Flink["Apache Flink\n(1h-30d Windows & CEP)"]
        Bus["Global Event Bus\n(Routes by home_region)"]
    end

    subgraph Region3["Region 3: Global Storage & ML Ops (Multi-Master & Hot Cache)"]
        Redis[("Redis Cluster\n(Features, Limits & State)")]
        Dynamo[("DynamoDB Global Tables\n(Multi-Master Zero-PII Log)")]
        Retrainer["Batch Retrainer\n(Nightly ML-2 Rollout)"]
        Encoder["Embedding / Encoder\n(PASS-Only Pipeline)"]
        VectorDB[("Vector DB (HNSW)\n(Tenant Filter + ANN)")]
    end

    subgraph Region4["Region 4: Autonomous Agentic RAG Cluster (<1% Gray Zone 50-80)"]
        TxH["Transaction Handler\n(Entry Orchestrator)"]
        Intent["Intent & Sub-Query\n(Decomposes S1, S2, S3)"]
        Retriever["Retriever Service\n(Hybrid Vector + Redis)"]
        Reranker["Re-Ranker\n(Top-50 ➔ Top-5)"]
        LLM["LLM Service + Limiter\n(Grounded JSON + Citations)"]
        SelfEval["Self-Evaluation Agent\n(Bounded Critic Max ≤ 2)"]
        RuleEngine["Rule Enforcement\n(100% Deterministic Code)"]
        Reporter["Reporting Agent\n(Multi-Sink Fan-Out)"]
    end

    %% Hot Sync Ingress Path
    Client <-->|"e1: swipe / wallet token"| Collector
    Collector <-->|"e2: raw PAN / token"| Anon
    Anon -.->|"e3: 1st-time reg (bypassed on repeat)"| Vault
    Anon <-->|"e4: sync mTLS gRPC: masked tx ↔ verdict"| GW
    GW <-->|"e5: evaluate ↔ verdict"| Router
    Router <-->|"e6: 1ms early rules + inline Lua"| Redis
    Router <-->|"e7: get risk score (0-100)"| ML
    Redis -->|"e8: read rolling features"| ML
    Dynamo -.->|"e9: 5-10ms cache-miss fallback"| ML

    %% Async Streaming & Feature Materialization (The Tee)
    Router -.->|"e10: async tx + pre-swipe snapshot"| Kafka
    Kafka -.->|"e11: keyed by account_token"| Flink
    Flink -.->|"e12: update 1h-30d features"| Redis
    Flink -.->|"e13: micro-batched write: Log + Profile"| Dynamo
    Dynamo -.->|"e14: PASS + FAIL + snapshot"| Retrainer
    Retrainer -.->|"e15: shadow / canary swap"| ML

    %% Notifications & Roaming
    Router -.->|"e18: soft decline / alert"| Bus
    Bus -.->|"e19: route to home country"| Notif
    Notif -.->|"e20: read-only resolve phone"| Vault
    Notif -.->|"e21: Push / SMS / 2FA globally"| Client

    %% Agentic RAG Scrutiny Flow
    Router -.->|"e22: <1% gray zone (50-80)"| TxH
    TxH -->|"e23: set PROCESSING (5m TTL)"| Redis
    TxH -.->|"e23b: optional parallel 2FA"| Bus
    TxH -->|"e24: tx + ML score"| Intent
    Intent -->|"e25: S1, S2, S3 sub-queries"| Retriever
    Retriever <-->|"e26: tenant filter + HNSW"| VectorDB
    Redis -->|"e27: 1-7d recent history"| Retriever
    Retriever -->|"e28: Top-50 candidates"| Reranker
    Reranker -->|"e29: Top-5 cited facts"| LLM
    LLM -->|"e30: draft JSON + citations"| SelfEval
    SelfEval -.->|"e31a: bounded retry ≤ 2"| Intent
    SelfEval -.->|"e31b: retry LLM + few-shot"| LLM
    SelfEval -->|"e32: grounded verdict"| RuleEngine
    Redis -->|"e33: hard compliance limits"| RuleEngine
    RuleEngine -->|"e34: final deterministic verdict"| Reporter

    %% Multi-Sink Reporting
    Reporter -->|"e35: flip state: PASS / FAIL"| Redis
    Reporter -->|"e36: UpdateItem: status + citations"| Dynamo
    Reporter -.->|"e37: final user notification"| Bus
    Reporter -->|"e38: Path B: real-time writeback"| Encoder
    Dynamo -.->|"e16: Path A: async PASS-only sync"| Encoder
    Encoder -->|"e17: upsert vector + metadata"| VectorDB
```

---

## 3. The 6 Architectural Lenses

The architecture is formally validated across 6 operational perspectives:

```
┌─────────────────────────────────────────────────────────────────────────────────────────┐
│                           System Operational Lenses                                     │
├───────────────────┬─────────────────────────────────┬───────────────────────────────────┤
│ Lens              │ Primary Flow                    │ Latency & Target SLA              │
├───────────────────┼─────────────────────────────────┼───────────────────────────────────┤
│ 1. sync           │ e1, e2, e4, e5, e6, e7, e8, e9  │ P99 < 500ms (Compute < 30ms)      │
│ 2. cross-border   │ e1, e2, e3, e4, e5, e9, e12,    │ Cross-Region RTT < 150ms          │
│                   │ e18, e19, e20, e21              │ Zero Citizen PII Egress           │
│ 3. roaming-alert  │ e1, e3, e6, e18, e19, e20, e21, │ Out-of-band Push/SMS 200-800ms   │
│                   │ e23b, e37                       │ Parallel 2FA Step-up              │
│ 4. async-mlops    │ e6, e7, e8, e10, e11, e12, e13, │ 100-300ms stream processing lag   │
│                   │ e14, e15                        │ Zero training-serving data skew   │
│ 5. agentic-rag    │ e6, e18, e22, e23, e23b, e24-e37│ 10-15s Bounded SLA Cap            │
│                   │                                 │ Max ≤ 2 Reflection Retries        │
│ 6. vector-sync    │ e16, e17, e26, e38              │ Sub-ms HNSW ANN Retrieval         │
│                   │                                 │ PASS-Only Vector Hygiene          │
└───────────────────┴─────────────────────────────────┴───────────────────────────────────┘
```

---

### Lens 1: Synchronous Hot Path (`sync`)
* **Execution Flow:** `client-pos <-> event-collector <-> anonymizer <-> global-api-gw <-> decision-router <-> ml-classifier`.
* **Early Redis Lua Short-Circuit (`e6`):**
  * Before invoking ML, the Decision Router executes a 1ms Redis Lua script to check hard blocklists, velocity spikes (e.g. 5 swipes in 30 seconds), and local card locks.
  * If a hard violation is found, it declines immediately down the same socket in $<5\text{ ms}$, saving ML inference compute.
* **Warm Feature Joining (`e8`):**
  * The ML Classifier reads pre-aggregated 10m/1h/30d velocity features from the local regional Redis replica ($1\text{--}2\text{ ms}$).
* **Socket Return:**
  * If Risk Score $>80$ (Approve) or $<50$ (Decline), the answer is flushed down the same multiplexed gRPC stream directly to the POS terminal. No distributed queue polling, zero reverse hops.

### Lens 2: Cross-Border Sovereignty (`cross-border`)
* **Stateless RAM HSM Ingress (`e2`, `e3`):**
  * The Anonymizer strips raw PAN, citizen identity, and phone numbers in national memory.
  * It generates an opaque irreversible token: `tok_usr_sha256(PAN + Salt)`.
  * **Critical Performance Optimization:** Repeat transactions do not write to the PII Vault. The token is derived statelessly in RAM in $<1\text{ ms}$, avoiding disk bottlenecks at 100k TPS.
* **Zero-PII Global Core:** Only masked tokens traverse the border to Region 2. All downstream logs, stream DAGs, feature tables, and vector embeddings contain strictly zero citizen PII.

### Lens 3: Roaming Alerts & Parallel 2FA (`roaming-alert`)
* **Home-Region Routing:** When a cardholder swipes abroad (e.g., US card in Tokyo), alerts flow from the Decision Router through the Global Event Bus (`e18`, `e19`), which routes the message back to the cardholder's sovereign home region.
* **Parallel 2FA Step-Up (`e23b`):**
  * For gray-zone transactions in e-commerce, the Transaction Handler fires an immediate 2FA challenge via the Event Bus while simultaneously launching the Agentic RAG audit.
  * While the user spends 15–20 seconds retrieving their OTP, the RAG cluster completes vector retrieval, re-ranking, and cited LLM evaluation. The audit report is ready before the OTP is entered!

### Lens 4: Asynchronous Streaming & Continuous MLOps (`async-mlops`)
* **The Async "Tee" (`e10`):** Fast-path transactions write a fire-and-forget event containing the transaction payload and the **pre-swipe feature snapshot** into Kafka/Redpanda via a **bounded non-blocking buffer/channel** (with an explicit drop-and-alert backpressure policy if the broker stalls) so broker lag can never leak into the `<500ms` P99 sync path.
* **Apache Flink Sliding Windows (`e11`, `e12`, `e13`):**
  * Flink workers partition events by `account_token` and maintain rolling sliding-window accumulators (10m, 1h, 24h, 30d) in local RocksDB.
  * Flink writes pre-computed feature strings to Redis (`e12`) and micro-batches durable transaction logs to DynamoDB (`e13`) every 200ms.
* **Batch Retrainer & Canary Deployment (`e14`, `e15`):**
  * Nightly batch jobs scan DynamoDB for the previous 24 hours of transactions (both PASS and FAIL with pre-swipe snapshots).
  * Retrained ML-2 models undergo offline canary validation before hot-swapping pointers in the ONNX runtime.

### Lens 5: Autonomous Agentic RAG Scrutiny (`agentic-rag`)
* **Bounded Coordinator (`e22`, `e23`):** The Transaction Handler marks the transaction `PROCESSING` in Redis with a strict 5-minute TTL to prevent indefinite hangs.
* **Sub-Query Decomposition (`e24`, `e25`):** Intent Agent breaks the anomaly into 3 targeted semantic queries:
  * $S_1$: *Geographic jump plausibility* (e.g. airport transit corridor).
  * $S_2$: *Spend magnitude variance against peer cohort*.
  * $S_3$: *Merchant category affinity*.
* **Hybrid Context Retrieval (`e26`, `e27`):** The Retriever Service queries Vector DB using tenant metadata filters for $S_1/S_2$ and HNSW ANN for $S_3$, while simultaneously fetching the user's last 7 days of recent raw transactions from Redis.
* **Precision Cross-Encoder Re-Ranking (`e28`, `e29`):** Refines Top-50 candidate embeddings down to the Top-5 cited facts, saving token budget and inference time.
* **Bounded Critic Reflection Loops (`e31a`, `e31b`):**
  * The Self-Evaluation Agent validates whether the LLM's proposed verdict is backed by concrete reference IDs.
  * If citations are missing or reasoning hallucinates, it triggers a retry with few-shot guidance—**capped at a strict maximum of $\le 2$ retries** to preserve the 10–15s SLA.
* **Deterministic Rule Enforcement (`e32`, `e33`, `e34`):** Hard code checks statutory limits, daily card caps, and sanctions from Redis. Even if the LLM recommends approval, deterministic code can issue a hard override to `DECLINE`.

### Lens 6: Dual-Path PASS-Only Vector Sync (`vector-sync`)
* **Vector DB Cleanliness Guarantee:** Only legitimate, verified approved transactions are indexed into the similarity search graph. If fraudulent transactions were embedded, ANN search would retrieve past fraud as "precedent for approval."
* **Dual-Path Ingestion Pipeline:**
  * **Path A (Bulk Fast-Path, `e16`):** Consumes approved transactions asynchronously from DynamoDB Streams into the Embedding Encoder.
  * **Path B (Real-Time Gray-Zone, `e38`):** The Reporting Agent immediately sends finalized gray-zone approvals to the Embedding Encoder for zero-lag semantic indexing.
  * **Upsert (`e17`):** Generates high-dimensional vector embeddings with `account_token` metadata for tenant-filtered HNSW indexing.

---

## 4. End-to-End Sequence Traces

### Sequence 1: Synchronous Hot Path (<500ms P99)

```mermaid
sequenceDiagram
    autonumber
    actor Terminal as Client / POS / Wallet
    participant Collector as Event Collector
    participant Anon as Anonymizer Unit (HSM)
    participant GW as Global API Gateway
    participant Router as Decision Router
    participant Redis as Redis Cluster
    participant ML as ML Classifier (ONNX)
    participant Kafka as Kafka + Flink Pipeline

    Terminal->>Collector: 1. Swipe / Card Token (Citizen PII)
    Collector->>Anon: 2. Forward Raw Ingress Payload
    Note over Anon: 3. Stateless HMAC-SHA256 in RAM (<1ms)<br/>Tokenizes PAN ➔ tok_usr_abc123
    Anon->>GW: 4. Sync mTLS gRPC: Masked Tx Payload
    GW->>Router: 5. Evaluate Transaction
    Router->>Redis: 6. 1ms Early Rules + Inline Lua Velocity
    Redis-->>Router: Early Rules OK, Velocity Clean
    Router->>ML: 7. Get Risk Score (0-100)
    Redis-->>ML: 8. Read Pre-Computed Features (1-2ms)
    ML->>ML: 9. ONNX Inference (15-25ms)
    ML-->>Router: Return Risk Score: 94 (Clean)

    par Async Feature Streaming ("The Tee")
        Router--)Kafka: 10. Async Tx + Pre-Swipe Snapshot
        Kafka--)Flink: Keyed by account_token
        Flink--)Redis: Update 1h-30d Sliding Windows
    and Synchronous Verdict Return (<50ms E2E)
        Router-->>GW: Verdict: APPROVED
        GW-->>Anon: 200 APPROVED
        Anon-->>Collector: 200 APPROVED
        Collector-->>Terminal: Print Receipt / Authorization Done
    end
```

---

### Sequence 2: Autonomous Agentic RAG Scrutiny (10–15s Gray Zone)

```mermaid
sequenceDiagram
    autonumber
    participant Router as Decision Router
    participant TxH as Transaction Handler
    participant Redis as Redis Cluster
    participant Intent as Intent & Sub-Query
    participant Ret as Retriever Service
    participant VDB as Vector DB (HNSW)
    participant Rerank as Re-Ranker
    participant LLM as LLM Service
    participant Eval as Self-Evaluation Agent
    participant Rule as Rule Enforcement
    participant Rep as Reporting Agent
    participant Dynamo as DynamoDB Global Tables
    participant Bus as Global Event Bus

    Router->>TxH: 1. Score 50-80: Gray Zone Anomaly
    TxH->>Redis: 2. SET status = PROCESSING (5m TTL)
    TxH-)Bus: 3. Optional: Trigger Parallel 2FA Challenge

    TxH->>Intent: 4. Decompose Tx + Risk Features
    Intent->>Ret: 5. Dispatch S1, S2, S3 Sub-Queries
    par Parallel Hybrid Retrieval (<5ms)
        Ret->>VDB: Tenant Filter + HNSW ANN Search
        VDB-->>Ret: Top-50 Historical Embeddings
    and
        Ret->>Redis: Fetch 1-7d Recent Spend Log
        Redis-->>Ret: Recent Raw Activity Records
    end

    Ret->>Rerank: 6. Top-50 Candidate Embeddings
    Rerank->>LLM: 7. Top-5 High-Precision Cited Facts (50-150ms)
    LLM->>Eval: 8. Draft Grounded JSON + Citations (3-5s)

    alt Reflection Check Failed & Retry Count < 2
        Eval-->>Intent: Bounded Retry with Guidance
    else Grounding Validated
        Eval->>Rule: 9. Forward Grounded Verdict
        Redis-->>Rule: Read Card Limits & Regulatory Constraints
        Rule->>Rule: 10. Deterministic Zero-Hallucination Policy Check
        Rule->>Rep: 11. Final Deterministic Verdict
    end

    par Multi-Sink Fan-Out (15-40ms)
        Rep->>Redis: 12. Flip State: PASS / FAIL
        Rep->>Dynamo: 13. UpdateItem: Status + Citations
        Rep-)Bus: 14. Dispatch Final User Push/SMS Event
        Rep->>Encoder: 15. Real-Time PASS-Only Vector Writeback
    end
```

---

## 5. Storage Tier Data Contracts & Key Models

### 1. Redis Cluster Schema
* **Rolling Velocity Key:** `vel:{account_token}`
  * Data Structure: Hashes with TTL.
  * Fields: `tx_count_10m`, `spend_10m`, `tx_count_1h`, `spend_1h`, `geo_jump_flag`, `last_lat`, `last_lon`, `last_ts`.
* **State & Processing Lock:** `state:tx:{tx_id}`
  * Value: `PROCESSING | APPROVED | DECLINED` (String, TTL: 300s).
* **Hard Compliance Limits:** `limits:{account_token}`
  * Fields: `daily_ceiling`, `intl_allowed`, `kyc_tier`, `frozen`.

### 2. DynamoDB Single-Table Design (`PaymentSecurityTxLog`)
* **Partition Key (PK):** `ACC#{account_token}`
* **Sort Key (SK):** `TX#{tx_id}`
* **Attributes:**
  * `timestamp` (ISO-8601 UTC)
  * `amount` (Number)
  * `currency` (String)
  * `merchant_category_code` (MCC)
  * `risk_score` (Number 0–100)
  * `verdict` (String: `APPROVED | DECLINED | CHALLENGED`)
  * `path` (String: `FAST_PATH | AGENTIC_RAG`)
  * `pre_swipe_features` (JSON Map of snapshot features)
  * `rag_citations` (List of Vector Reference IDs, empty for Fast-Path)
  * `eval_retries` (Number: 0, 1, or 2)
  * `ttl` (Unix timestamp, 90-day data retention)

### 3. OpenSearch HNSW Vector Index Mapping
```json
{
  "settings": {
    "index": {
      "knn": true,
      "knn.algo_param.ef_search": 100
    }
  },
  "mappings": {
    "properties": {
      "account_token": { "type": "keyword" },
      "merchant_category": { "type": "keyword" },
      "geo_country": { "type": "keyword" },
      "amount_tier": { "type": "keyword" },
      "timestamp": { "type": "date" },
      "behavioral_vector": {
        "type": "knn_vector",
        "dimension": 256,
        "method": {
          "name": "hnsw",
          "space_type": "cosinesimil",
          "engine": "nmslib",
          "parameters": {
            "ef_construction": 128,
            "m": 16
          }
        }
      }
    }
  }
}
```

---

## 6. Local Emulation & Testing Strategy with Floci

To build, test, and verify this architecture locally without cloud costs, we employ **Floci** (`floci-io/floci`) as our local AWS environment:

1. **DynamoDB Global Tables:** Emulated by Floci's native DynamoDB engine. Tests Single-Table Design, CRUD operations, GSI queries, and `UpdateItem` concurrency.
2. **Redis Cluster (ElastiCache):** Floci manages a real Docker container running **Redis/Valkey**, permitting exact execution of inline Lua velocity scripts.
3. **Vector DB (OpenSearch HNSW):** Floci spins up a real `opensearchproject/opensearch` container, executing exact k-NN HNSW vector similarity searches with metadata filtering.
4. **Notification SQS & DLQ:** Floci native SQS engine tests dead-letter redrive, exponential retry backoff, and poison-pill transaction isolation.
5. **KMS & Payment Cryptography:** Validates HMAC-SHA256 token derivation, key rotation, and envelope encryption.
6. **Local LLM Harness:** Connects the Agentic RAG cluster to local Ollama (`llama3:8b` / `qwen2.5:7b`) or live Gemini/Claude API keys.

---

## 7. Verification & Deliverables Summary

| Deliverable | Location | Description |
| :--- | :--- | :--- |
| **Interactive Blueprint Visualizer** | [architecture-diagram.html](file:///Users/arunap/Project/Lab/payment-security-system/architecture-diagram.html) | Standalone interactive SVG/HTML viewer with 6-lens toggles, animated edge signal pulses, node selection drawer, search, and pan/zoom. |
| **Raw Blueprint JSON Specification** | [final-blueprint.json](file:///Users/arunap/Project/Lab/payment-security-system/final-blueprint.json) | The definitive schema specification defining all 4 regions, 24 nodes, 40 edges, coordinates, and lens mappings. |
| **Technical System Design** | [PAYMENT_SECURITY_SYSTEM_DESIGN.md](file:///Users/arunap/Project/Lab/payment-security-system/PAYMENT_SECURITY_SYSTEM_DESIGN.md) | Comprehensive engineering specification, Mermaid sequence diagrams, storage schemas, and SLA contracts. |
