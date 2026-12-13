# Sovereign Ingress Hardening — Go Internals & Security Learnings

Concise engineering notes for each hardening fix applied to `services/sovereign-ingress` so any future session understands *why* the code is structured this way.

## 1. End-to-End `RedactedString` + `defer clear(plaintext)`
- **Problem:** Calling `.Expose()` inside `HandleEnroll` turned PII into plain `string`s on `vault.IdentityInput` (and `vault.IdentityOutput` returned plain `string`s). Once unwrapped, `slog` or `json.Marshal` could leak PII downstream. Additionally, `json.Marshal(sealedPIIPayload{...})` left raw PII bytes in heap memory.
- **Fix:** Keep `redact.RedactedString` on `IdentityInput` and `IdentityOutput`; call `.Expose()` only at the leaf sink right before `json.Marshal` inside `PostgresVault.Upsert`. Use Go's built-in `clear()` on both `dekOut.Plaintext` and the marshaled `plaintext` slice via `defer clear(...)`.
- **Key Takeaway:** `[]byte` has a mutable backing array so `clear()` zeroes the actual RAM; Go `string` is immutable, so keep secrets in `RedactedString` until the final crypto/network boundary.

## 2. AES-GCM Additional Authenticated Data (AAD)
- **Problem:** Calling `gcm.Seal(nil, nonce, plaintext, nil)` authenticates the ciphertext blob, but not *which database row* it belongs to. An attacker with SQL write access could swap Alice's encrypted columns into Bob's row.
- **Fix:** Pass `[]byte(accountToken)` as the 4th argument (`aad`) to both `gcm.Seal` and `gcm.Open`. Decryption now fails if the ciphertext is moved to any other `account_token` row.

## 3. Strict ASCII Card Validation (UTF-8 Bytes vs. Runes)
- **Problem:** `len(s)` counts UTF-8 **bytes**, whereas `for _, ch := range s` + `unicode.IsDigit(ch)` decodes **runes** and accepts non-ASCII Unicode digits (e.g., 6 Devanagari digits = 18 bytes, passing a `12–19` length check and corrupting `rawCard[len-4:]`).
- **Fix:** Validate card digits strictly byte-by-byte (`s[i] < '0' || s[i] > '9'`).

## 4. Consumer-Defined Interface & Typed-Nil Guard
- **Problem:** Importing `vault.Repository` into `collector` exposed `GetByAccountToken` (decryption) to payment ingress. Also, passing a typed-nil pointer (`(*FlociHSMTokenizer)(nil)`) into an interface parameter bypasses `== nil` because the interface holds `(type, nil)`.
- **Fix:** Define a 1-method `IdentityUpserter` interface inside `collector` (compile-time least privilege + simpler test mocks) and check `isNilInterface(...)` in `NewHandler`.

## 5. HTTP Body Cap, Trailing JSON, Slowloris & `run(ctx)`
- **Body & Slowloris:** Wrap `r.Body` with `http.MaxBytesReader(w, r.Body, 64<<10)` (returning `413` on `*http.MaxBytesError`), reject trailing JSON tokens (`dec.Decode(&struct{}{}) != io.EOF`), and set `ReadHeaderTimeout` on `http.Server`.
- **`run(ctx) error`:** `log.Fatalf` calls `os.Exit(1)` and skips `defer deps.Close()` / `defer shutdownTracer(...)`. Moving startup into `run(ctx) error` ensures defers unwind in LIFO order before `os.Exit(1)`.

## 6. Client Disconnects (`context.Canceled`) vs. Gateway Outages
- **Fix:** Check `errors.Is(err, context.Canceled)` / `codes.Canceled` separately from `DeadlineExceeded` / `Unavailable` in `HandleAuthorize`, returning `499 REQUEST_CANCELED` with `slog.Warn` instead of firing false `503` error alerts.

## 7. In-Process Bulkhead on `POST /v1/enroll`
- **Fix:** Gate `/v1/enroll` with a bounded channel semaphore (`enrollSem`, capacity `64`) so a bulk enrollment spike or Postgres stall fails fast (`503 SERVICE_BUSY`) without starving `/v1/payments/authorize`.
