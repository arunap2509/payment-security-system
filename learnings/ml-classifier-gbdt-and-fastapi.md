# ML Classifier — LightGBM vs. XGBoost & FastAPI Serving

Concise notes from Milestone 2C (`services/ml-classifier`):

- **Why Sparkov-style Synthetic Data (`dataset.py`):** Generates 60k Zero-PII card transactions matching `decision-router`'s exact 7 inference features (`amount_minor`, `is_ecom`, `mcc_risk_tier`, `swipes_10m`, `spend_1h_minor`, `hour_of_day`, `amount_to_1h_ratio`), eliminating training-serving skew.
- **XGBoost `min_child_weight` Gotcha:** Unlike LightGBM's `min_data_in_leaf` (raw row count), XGBoost's `min_child_weight` is **sum of Hessians** $p(1-p)$. At a ~4% fraud rate ($p(1-p) \approx 0.038$), `min_child_weight=50` required ~1,300 rows per leaf and starved splits (`PR-AUC 0.649`); lowering to `5` unlocked `PR-AUC 0.8710`.
- **LightGBM vs. XGBoost Benchmark (60k 80/20 split):**
  - LightGBM (`@157`): `ROC-AUC 0.9938`, `PR-AUC 0.8611`, `1-row P99 = 0.123ms`
  - XGBoost (`@150`): `ROC-AUC 0.9943`, `PR-AUC 0.8710`, `1-row P99 = 0.293ms`
- **Go → Python OTel Propagation (`http_client.go`):** `decision-router` injects W3C `traceparent` headers into `POST /v1/score` via `otel.GetTextMapPropagator().Inject(...)`, linking Go and FastAPI spans in one Jaeger waterfall.
