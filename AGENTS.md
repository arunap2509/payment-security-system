# AGENTS.md — Repository Rules & Context Map

Concise instructions and navigation map for any coding agent or developer working in this repository.

## 1. Repository Map
* **Master Blueprint:** [final-blueprint.json](file:///Users/arunap/Project/Lab/payment-security-system/final-blueprint.json)
* **Interactive Diagram:** [architecture-diagram.html](file:///Users/arunap/Project/Lab/payment-security-system/architecture-diagram.html)
* **Phase 1 Tech Stack:** [PHASE_1_TECH_STACK_AND_ARCHITECTURE.md](file:///Users/arunap/Project/Lab/payment-security-system/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md)
* **Feature Specs & Task Memory:** [plans/features/phase-1/README.md](file:///Users/arunap/Project/Lab/payment-security-system/plans/features/phase-1/README.md)

## 2. Engineering & Agent Rules
1. **No Magic Strings:** Move recurring literals (channels, currencies, regions, verdict codes, token prefixes, OTel keys) into a dedicated `constants.go` file.
2. **Never Leak PII:** Sensitive user/card inputs must be wrapped in a redacted type and must never appear in logs, metrics, or traces.
3. **Follow Feature Specs:** Read the active spec under `plans/features/` before implementing; do not invent unapproved architectural changes or expand scope silently.
4. **Red-Green-Refactor:** Write failing unit tests before implementation code, and verify all checks pass after edits.
5. **Protected Guard Files:** Never weaken, skip, or bypass `Makefile`, `.githooks/pre-commit`, or existing test assertions to make a failing check pass.
6. **Persistent Memory:** Update `plans/features/phase-1/README.md` (and the active spec) when milestones are completed or new gaps are discovered.

## 3. Harness Commands (Layer 2 Guard)
* `make guard` — Formatting, `go vet`, `go mod verify`, and secret scan.
* `make test` — Run Go unit tests (`-race`).
* `make check` — Run `guard` + `test` (enforced by `.githooks/pre-commit`).
* Enable local git hooks once: `make hooks`
