# Phase A Infra Learnings (Postgres 19 & Floci Payment Cryptography)

1. **PostgreSQL 18+/19 Container Volume Path:** Official `postgres:18+` / `19-alpine` images require mounting volumes at `/var/lib/postgresql` rather than `/var/lib/postgresql/data` (so PG creates versioned subdirectories cleanly for `pg_upgrade`).
2. **AWS Payment Cryptography (`HMAC_SHA256`):**
   * `CreateKey` with `KeyAlgorithm: HMAC_SHA256` requires `KeyUsage: TR31_M7_HMAC_KEY` (`TR31_M3_ISO_9797_3_MAC_KEY` only allows `TDES_2KEY`/`TDES_3KEY`).
   * `GenerateMac` uses `MacAlgorithm: HMAC` (the key itself carries the `SHA-256` hash spec).
3. **Floci Healthcheck:** `floci/floci:2.6.0` does not bundle `curl`; use `bash -c 'echo > /dev/tcp/127.0.0.1/4566'`.
4. **Jaeger v2 (`jaegertracing/jaeger:2.23.0`) OTLP & Query API:** `otlptracehttp.WithEndpointURL` does not auto-append `/v1/traces` (must pass `http://localhost:4318/v1/traces`). Jaeger v2's trace query API is `/api/v3/traces` (with `query.start_time_min`/`max`).
