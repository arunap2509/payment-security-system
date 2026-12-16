.PHONY: guard test test-unit test-integration check fmt hooks infra-up infra-down infra-bootstrap migrate-up migrate-status certs-dev seed-rules

GO_MODS := $(wildcard services/*/go.mod)

hooks:
	@if [ -d .git ]; then git config core.hooksPath .githooks && echo "Git hooks path set to .githooks"; else echo "No .git directory yet; skipping git config"; fi

fmt:
	@for mod in $(GO_MODS); do \
		dir=$$(dirname $$mod); \
		gofmt -w $$dir; \
	done

guard:
	@echo "==> [Guard] Checking formatting, go vet, and go mod verify..."
	@if [ -z "$(GO_MODS)" ]; then \
		echo "    (No Go modules under services/*/go.mod yet — skipping Go checks)"; \
	else \
		for mod in $(GO_MODS); do \
			dir=$$(dirname $$mod); \
			UNFMT=$$(gofmt -l $$dir); \
			if [ -n "$$UNFMT" ]; then echo "FAIL: Unformatted Go files in $$dir:\n$$UNFMT"; exit 1; fi; \
			(cd $$dir && go vet ./...); \
			if [ -f "$$dir/go.sum" ]; then (cd $$dir && go mod verify); fi; \
		done; \
	fi
	@echo "==> [Guard] Scanning staged and tracked files for secrets..."
	@if [ -d .git ]; then \
		if { git ls-files; git diff --cached --name-only; } | grep -E '(^|/)\.env($|\.)' | grep -v '\.env\.example$$' >/dev/null 2>&1; then \
			echo "FAIL: Tracked or staged .env file detected"; exit 1; \
		fi; \
		if git grep --cached -nE 'AKIA[0-9A-Z]{16}|-----BEGIN [A-Z ]*PRIVATE KEY-----|gh[po]_[A-Za-z0-9]{36}' 2>/dev/null || \
		   git grep -nE 'AKIA[0-9A-Z]{16}|-----BEGIN [A-Z ]*PRIVATE KEY-----|gh[po]_[A-Za-z0-9]{36}' 2>/dev/null; then \
			echo "FAIL: Potential hardcoded secret or private key found"; exit 1; \
		fi; \
	fi
	@echo "==> [Guard] PASS"

test-unit:
	@echo "==> [Test: Unit] Running Go unit tests (-short -race)..."
	@if [ -z "$(GO_MODS)" ]; then \
		echo "    (No Go modules under services/*/go.mod yet — skipping Go unit tests)"; \
	else \
		for mod in $(GO_MODS); do \
			dir=$$(dirname $$mod); \
			(cd $$dir && go test -short -race ./...); \
		done; \
	fi

test-integration:
	@echo "==> [Test: Integration] Running all Go tests including live Docker/Floci..."
	@if [ -z "$(GO_MODS)" ]; then \
		echo "    (No Go modules under services/*/go.mod yet — skipping integration tests)"; \
	else \
		for mod in $(GO_MODS); do \
			dir=$$(dirname $$mod); \
			(cd $$dir && go test -race -count=1 ./...); \
		done; \
	fi

test: test-unit

check: guard test-unit

infra-up:
	docker compose -f infra/docker-compose.yml up -d

infra-down:
	docker compose -f infra/docker-compose.yml down

infra-bootstrap: infra-up
	./infra/scripts/bootstrap-floci.sh

migrate-up:
	cd services/sovereign-ingress && MIGRATIONS_DIR=$(CURDIR)/infra/migrations go run ./cmd/migrate up

migrate-status:
	cd services/sovereign-ingress && MIGRATIONS_DIR=$(CURDIR)/infra/migrations go run ./cmd/migrate status

certs-dev:
	./infra/scripts/gen-dev-certs.sh

seed-rules:
	./infra/scripts/seed-rules.sh
