# AGENTS.md — Repository Rules & Context Map

Concise instructions and navigation map for any coding agent or developer working in this repository.

## 1. Repository Map
* **Master Blueprint:** [final-blueprint.json](file:///Users/arunap/Project/Lab/payment-security-system/final-blueprint.json)
* **Interactive Diagram:** [architecture-diagram.html](file:///Users/arunap/Project/Lab/payment-security-system/architecture-diagram.html)
* **Phase 1 Tech Stack:** [PHASE_1_TECH_STACK_AND_ARCHITECTURE.md](file:///Users/arunap/Project/Lab/payment-security-system/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md)
* **Feature Specs & Task Memory:** [plans/features/phase-1/README.md](file:///Users/arunap/Project/Lab/payment-security-system/plans/features/phase-1/README.md)
* **Global CLI Helper Reference:** [COMMANDS.md](file:///Users/arunap/Project/Lab/payment-security-system/COMMANDS.md)
* **Architecture Learnings:** [learnings/README.md](file:///Users/arunap/Project/Lab/payment-security-system/learnings/README.md)

## 2. Engineering & Agent Rules
1. **Use Latest Verified Versions:** Always verify and use the latest stable release for languages, libraries, and container images (via live CLI, Docker Hub, or GitHub Releases—never from memory), unless a documented compatibility issue prevents it.
2. **Confirm Packages First:** Before implementing, always ask for confirmation on the packages/libraries we plan to use—never default to or add dependencies silently.
2. **Separation of Concerns:** Keep files focused and small; never dump large amounts of unrelated logic into a single file.
3. **Separate I/O Models & Minimal DB Reads:** Input and output models must be distinct types. When querying a database, fetch only the columns strictly required (no `SELECT *`).
4. **No Magic Strings:** Move recurring literals (channels, currencies, regions, verdict codes, token prefixes, OTel keys) into a dedicated `constants.go` file.
5. **Never Leak PII:** Sensitive user/card inputs must be wrapped in a redacted type and must never appear in logs, metrics, or traces.
6. **Follow Feature Specs:** Read the active spec under `plans/features/` before implementing; do not invent unapproved architectural changes or expand scope silently.
7. **Red-Green-Refactor:** Write failing unit tests before implementation code, and verify all checks pass after edits.
8. **Protected Guard Files:** Never weaken, skip, or bypass `Makefile`, `.githooks/pre-commit`, or existing test assertions to make a failing check pass.
9. **Commit at Logical Checkpoints:** Commit changes whenever a logical milestone/checkpoint passes checks.
10. **Reviewer Agent Guardrail:** Before spinning up a reviewer agent, always ask the user which files to exclude and what the reviewer should *not* do.
11. **Log New CLI Commands:** Whenever a new CLI command is introduced or used, add it to [COMMANDS.md](file:///Users/arunap/Project/Lab/payment-security-system/COMMANDS.md) explaining *why* and *when* to use it.
12. **Maintain `learnings/` Concisely:** When implementation reveals a new architectural concept or deep-dive topic, add a brief, high-signal note in `learnings/`—never bloat it with raw dumps.
13. **Persistent Memory:** Update `plans/features/phase-1/README.md` (and the active spec) when milestones are completed or new gaps are discovered.

## 3. Harness Commands (Layer 2 Guard)
* `make guard` — Formatting, `go vet`, `go mod verify`, and secret scan.
* `make test` — Run Go unit tests (`-race`).
* `make check` — Run `guard` + `test` (enforced by `.githooks/pre-commit`).
* Enable local git hooks once: `make hooks`
