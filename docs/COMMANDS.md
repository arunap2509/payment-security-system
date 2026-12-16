# Global CLI Helper Commands

Reference of CLI commands used in this repository—why each exists and when to use it.

| Command | Why Use It | When to Use It |
| :--- | :--- | :--- |
| `make hooks` | Points local Git to `.githooks/` so Layer 2 Guard checks run automatically on every commit. | Once after cloning or initializing the repo. |
| `make guard` | Runs `gofmt -l`, `go vet`, `go mod verify`, and tracked-file secret/env scans across all `services/*/go.mod`. | Before committing or after editing Go/infra files. |
| `make test-unit` | Runs fast Go unit tests (`go test -short -race ./...`) across all `services/*/go.mod`. | During Red-Green-Refactor cycles (and automatically in pre-commit). |
| `make test-integration` | Runs full Go integration tests (`go test -race -count=1 ./...`) against live Docker/Floci/Postgres. | Manually or in CI after `docker compose up`. |
| `make check` | Runs both `make guard` and `make test-unit`. | At every logical checkpoint (enforced by `.githooks/pre-commit`). |
| `open -a "Google Chrome" docs/architecture-diagram.html` | Opens the interactive architecture blueprint in Chrome. | When inspecting regions, nodes, edges, or operational lenses visually. |
| `aws --version` | Verifies local AWS CLI installation (used with `--endpoint-url=http://localhost:4566` for Floci). | Before running Floci bootstrap or inspecting local DynamoDB/SQS/KMS. |
| `gh repo edit <owner>/<repo> --visibility public` | Changes GitHub repository visibility via CLI. | When opening a private repo for external review. |
| `make infra-up` | Starts local Floci, PostgreSQL 19, and Jaeger v2 containers via `infra/docker-compose.yml`. | Before running migrations, bootstrap, or local services. |
| `make infra-bootstrap` | Starts infra and idempotently provisions Floci KMS + Payment Cryptography keys into `.env.local`. | On first local setup or after wiping containers. |
| `make infra-down` | Stops and removes local infra containers. | When shutting down local dev environment. |
| `make migrate-up` | Applies pending Goose SQL migrations (`infra/migrations/`) to PostgreSQL 19. | Once after `make infra-up` or when adding a new migration file. |
| `make migrate-status` | Displays applied vs. pending Goose migrations in PostgreSQL 19. | When verifying schema state before starting services. |
| `make certs-dev` | Generates gitignored local dev mTLS certs (`infra/certs/`) for `sovereign-ingress` ↔ `global-api-gw` (Envoy). | Once before starting `global-api-gw` in Docker Compose. |
| `make seed-rules` | Populates `pss-redis` with deterministic Risk Ops rules (`cfg:blocked_mccs`, `cfg:denylist_merchants`, `cfg:blocked_regions`, `cfg:rule_thresholds`). | After starting `pss-redis` or updating Risk Ops policy rules. |
