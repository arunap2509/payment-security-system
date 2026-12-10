# Phase 1: Real-Time Fast-Path & Sovereign Foundation — Feature Index

> **Master Blueprint:** [final-blueprint.json](file:///Users/arunap/Project/Lab/payment-security-system/final-blueprint.json)  
> **Phase 1 Tech Stack:** [PHASE_1_TECH_STACK_AND_ARCHITECTURE.md](file:///Users/arunap/Project/Lab/payment-security-system/PHASE_1_TECH_STACK_AND_ARCHITECTURE.md)

This directory breaks Phase 1 into self-contained, reviewable feature specifications so work can span independent sessions and pass **Elephant-Goldfish Model (EGM)** reviews (`egm-review`).

## Feature Roadmap

| Order | Feature Spec | Components Covered | Status |
| :--- | :--- | :--- | :--- |
| **01** | [01-sovereign-ingress-flow.md](file:///Users/arunap/Project/Lab/payment-security-system/plans/features/phase-1/01-sovereign-ingress-flow.md) | `event-collector`, `anonymizer`, `pii-vault` (+ `infra` bootstrap) | Approved (EGM PASS — Ready to Build) |
| **02** | `02-global-core-fast-path.md` *(Planned)* | `global-api-gw` (Envoy), `decision-router` (Go), `redis-cluster`, `ml-classifier` (`leaves` / FastAPI) | Pending |
| **03** | `03-async-streaming-durability.md` *(Planned)* | `kafka-cluster` (Redpanda), `apache-flink` (2.3 SQL), `dynamodb` (3 tables) | Pending |
| **04** | `04-out-of-band-notifications.md` *(Planned)* | `global-event-bus` (EventBridge), `in-country-notif` (Floci SQS+DLQ) | Pending |
