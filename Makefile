.PHONY: guard test check fmt hooks

GO_SVC_DIR := services/sovereign-ingress

hooks:
	@if [ -d .git ]; then git config core.hooksPath .githooks && echo "Git hooks path set to .githooks"; else echo "No .git directory yet; skipping git config"; fi

fmt:
	@if [ -d "$(GO_SVC_DIR)" ]; then gofmt -w $(GO_SVC_DIR); fi

guard:
	@echo "==> [Guard] Checking secrets & formatting..."
	@if [ -d "$(GO_SVC_DIR)" ] && [ -f "$(GO_SVC_DIR)/go.mod" ]; then \
		UNFMT=$$(gofmt -l $(GO_SVC_DIR)); \
		if [ -n "$$UNFMT" ]; then echo "FAIL: Unformatted Go files:\n$$UNFMT"; exit 1; fi; \
		(cd $(GO_SVC_DIR) && go vet ./...); \
		if [ -f "$(GO_SVC_DIR)/go.sum" ]; then (cd $(GO_SVC_DIR) && go mod verify); fi; \
	else \
		echo "    (No Go module in $(GO_SVC_DIR) yet — skipping Go checks)"; \
	fi
	@echo "==> [Guard] Checking for hardcoded AWS secret patterns..."
	@if grep -rnE "AKIA[0-9A-Z]{16}" services/ infra/ 2>/dev/null; then \
		echo "FAIL: Potential hardcoded AWS access key found"; exit 1; \
	fi
	@echo "==> [Guard] PASS"

test:
	@echo "==> [Test] Running Go unit tests..."
	@if [ -d "$(GO_SVC_DIR)" ] && [ -f "$(GO_SVC_DIR)/go.mod" ]; then \
		(cd $(GO_SVC_DIR) && go test -race ./...); \
	else \
		echo "    (No Go module in $(GO_SVC_DIR) yet — skipping Go tests)"; \
	fi

check: guard test
