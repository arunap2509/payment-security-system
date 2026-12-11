# Real-Time Global Payment Security System

A dual-tier, zero-PII global payment fraud and security system designed for sub-500ms synchronous authorization (`>99%` of traffic) and bounded `10–15s` Agentic RAG auditing (`<1%` gray zone), emulated locally with **Floci**, **PostgreSQL 19**, **Redpanda**, **Apache Flink**, **Redis**, and **Jaeger**.

## Documentation & Blueprints
* **System Architecture & Design:** [docs/PAYMENT_SECURITY_SYSTEM_DESIGN.md](docs/PAYMENT_SECURITY_SYSTEM_DESIGN.md)
* **Interactive Blueprint Diagram:** [docs/architecture-diagram.html](docs/architecture-diagram.html) ([docs/final-blueprint.json](docs/final-blueprint.json))
* **Phase 1 Tech Stack:** [docs/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md](docs/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md)
* **Phase 1 Feature Roadmap:** [plans/features/phase-1/README.md](plans/features/phase-1/README.md)
* **Agent Rules & Context Map:** [AGENTS.md](AGENTS.md)
* **CLI Helper Reference:** [docs/COMMANDS.md](docs/COMMANDS.md)

## Local Setup & Harness Checks
```bash
# Enable pre-commit guardrails once
make hooks

# Run formatting, go vet, go mod verify, secret scan, and unit tests
make check

# Run live integration tests (once infra/ and services/ are running)
make test-integration
```
