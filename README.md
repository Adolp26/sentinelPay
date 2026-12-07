# SentinelPay

**English** | [Português](README.pt-BR.md)

> A study platform for payment fraud detection. Every payment attempt receives **APPROVE**, **REVIEW** or **DECLINE** in real time, along with the reasons. Suspicious cases are investigated afterwards, with AI support and human review.

> This README describes the **complete system**. See [Current status](#current-status) for what already exists. No real money, banks or cards are involved.

## Goals

1. **Prevent duplicate charges.** A retried request must never create a second payment.
2. **Decide in real time.** Every payment gets APPROVE, REVIEW or DECLINE while the customer waits.
3. **Explain every decision.** Each result lists the reasons behind it.
4. **Keep an audit trail.** Decisions are stored with the rules and model versions used.
5. **Detect fraud networks.** Link accounts, devices, cards and IPs to find coordinated activity.
6. **Support human investigation.** Suspicious cases reach analysts, with AI-assisted reports.
7. **Learn from outcomes.** Analyst feedback improves future decisions.
8. **Stay observable and resilient.** The system can be monitored, and a failing component does not stop payments.

## Getting started

Requirements: the Go version set in `go.mod`, Docker, `make` and [goose](https://github.com/pressly/goose). [sqlc](https://sqlc.dev) is only needed when changing queries.

```bash
cp .env.example .env
make up            # starts PostgreSQL
make migrate-up    # creates the tables
make run           # starts the API on port 8080
```

Create a payment of R$ 25.00 (amounts are sent in cents):

```bash
curl -i -X POST localhost:8080/v1/payments -H "Content-Type: application/json" -H "Idempotency-Key: order-1" -d '{"merchant_id":"m1","customer_id":"c1","amount":2500,"currency":"BRL"}'
```

| Command | Purpose |
|---|---|
| `make test` | Tests with the race detector (requires a C compiler) |
| `make check` | Formatting, vet and tests |
| `make sqlc` | Generates the query code |
| `make migrate-status` | Shows applied migrations |

## Overview

```mermaid
flowchart TB
    M[Merchant / Simulator] -->|HTTP| API[Payment API]

    subgraph sync [Critical path: the customer is waiting]
        API --> RISK[Risk Engine]
        RISK --> FEAT[Features]
        FEAT --> REDIS[(Redis)]
        RISK --> RULES[Rules Engine]
        RISK -->|HTTP| ML[ML Service - Python]
        RULES --> POLICY[Decision Policy]
        ML --> POLICY
        POLICY --> REC[Decision Recorder]
    end

    REC -->|same transaction| PG[(PostgreSQL + outbox)]
    REC -->|after commit| API

    subgraph async [Asynchronous path: after the response]
        PG --> PUB[Outbox Publisher]
        PUB --> BUS[(Kafka / Redpanda)]
        BUS --> WORKER[Workers]
        WORKER --> GRAPH[Fraud Graph]
        WORKER --> CASES[Case Management]
        GRAPH -->|signals| CASES
        CASES --> AI[AI Investigation]
        AI --> HUMAN[Analyst]
        CASES --> HUMAN
    end

    HUMAN -->|feedback| DATA[Dataset]
    DATA -->|controlled retraining| ML
```

**The core idea:** decide fast, investigate calmly. An investigation never changes a decision that was already returned.

## Modules

### Payment API
- Validates the request and guarantees idempotency
- Input: HTTP
- Output: payment, decision and reasons

### Risk Engine
- Coordinates features, rules, model and policy
- Input: payment
- Output: decision

### Features
- Summarize behavior: averages, counters and known devices
- Storage: Redis

### Rules Engine
- Runs pure rules that never fetch data
- Output: list of weighted reasons

### ML Service
- Receives features and returns a score
- Runs in Python, separate from the API
- If it goes down, decisions continue with rules and the fallback policy

### Events and Outbox
- Publish what happened without losing events
- Delivery may repeat, so consumers are idempotent

### Fraud Graph
- Finds suspicious relationships between entities
- Output: signals, never proof

### Case Management
- Organizes investigations and analyst feedback

### AI Investigation
- Summarizes evidence and produces verifiable reports
- Does not approve, decline or change decisions

### Observability and Security
- Apply across all modules

## How modules communicate

| From | To | Channel | On failure |
|---|---|---|---|
| Merchant | Payment API | HTTP | Retries with the same key |
| Payment API | Risk Engine | Go call | Returns an error |
| Risk Engine | Redis | Network | Fallback with fewer features |
| Risk Engine | ML Service | HTTP with deadline | Rules + fallback |
| Risk Engine | PostgreSQL | SQL in a transaction | Does not confirm the decision |
| Outbox | Kafka | Publishing | Event waits in the outbox |
| Kafka | Workers | Event consumption | Retry and dead letter queue |
| Cases | AI | Asynchronous processing | Analyst continues without the report |

Fallbacks are proposals; the final decisions are still to be made.

## Payment flow

```mermaid
sequenceDiagram
    participant L as Merchant
    participant A as Payment API
    participant R as Risk Engine
    participant F as Redis
    participant M as ML
    participant D as PostgreSQL

    L->>A: POST /v1/payments + Idempotency-Key
    A->>A: validate request
    A->>R: assess
    R->>F: load features
    R->>R: run rules
    R->>M: request score
    R->>R: apply policy
    R->>D: key + payment + decision + outbox
    D-->>R: commit
    R-->>A: decision and reasons
    A-->>L: APPROVE / REVIEW / DECLINE
    R->>F: update features
```

> The exact position of the replay check and of the feature update will be defined when Phase 2 is integrated.

## Idempotency

```mermaid
flowchart TD
    A[Request arrives] --> B{Valid key?}
    B -->|no| E400[400]
    B -->|yes| C{Readable JSON?}
    C -->|no| E400
    C -->|yes| V{Valid data?}
    V -->|no| E422[422]
    V -->|yes| K{Key already used by this merchant?}
    K -->|no| N[Store key and payment together: 201]
    K -->|yes, same content| R[Return the original]
    K -->|yes, different content| E409[409]
```

## How a decision is made

```mermaid
flowchart LR
    P[Payment] --> I[RiskInput]
    F[Features] --> I
    I --> R1[HIGH_AMOUNT]
    I --> R2[HIGH_VELOCITY]
    I --> R3[NEW_DEVICE]
    I --> ML[Model score]
    R1 --> S[Score from 0 to 1]
    R2 --> S
    R3 --> S
    ML --> S
    S --> D{Policy}
    D -->|low| AP[APPROVE]
    D -->|medium| RE[REVIEW]
    D -->|high| DE[DECLINE]
```

- Initial thresholds: **0.30** and **0.75**, configurable and not calibrated yet
- Scores combine rule weights as independent probabilities (noisy-OR): `score = 1 - (1 - w1) * (1 - w2) * ...`. More signals raise the score, each one less than the previous

## Case lifecycle

```mermaid
stateDiagram-v2
    [*] --> OPEN
    OPEN --> INVESTIGATING
    INVESTIGATING --> WAITING_FOR_REVIEW
    WAITING_FOR_REVIEW --> CONFIRMED_FRAUD
    WAITING_FOR_REVIEW --> FALSE_POSITIVE
    CONFIRMED_FRAUD --> CLOSED
    FALSE_POSITIVE --> CLOSED
```

## Main data

```mermaid
erDiagram
    PAYMENT ||--o{ IDEMPOTENCY_KEY : "identified by"
    PAYMENT ||--o{ RISK_DECISION : "receives"
    PAYMENT ||--o{ FRAUD_SIGNAL : "generates"
    PAYMENT ||--o{ FRAUD_CASE : "may open"
    MODEL_VERSION |o--o{ RISK_DECISION : "scores"
```

Today, `payments` and `idempotency_keys` exist.

## Use cases

| Situation | Signals | Expected result |
|---|---|---|
| Ordinary purchase | None | APPROVE |
| Amount above the usual | HIGH_AMOUNT | REVIEW |
| Burst on a new device with a high amount | All three rules | DECLINE |
| Retry after a network failure | Same key | Original payment |
| Several accounts on one device | Graph | Case for analysis |
| Model unavailable | ML failure | Rules + fallback |

## Code organization

**Today:**
```
cmd/api/                     program entry point and middleware
internal/config/             configuration
internal/payment/            payment: HTTP, business rules and repository
internal/payment/paymentdb/  code generated by sqlc
internal/platform/           database and HTTP responses
internal/risk/               rules, rule engine and decision policy
migrations/                  database evolution
```

**In upcoming phases:**
```
cmd/risk-worker, event-worker, admin-api
internal/fraud, cases, investigation, events, model, observability
ml/    training and inference service
ai/    prompts, retrieval and evaluation
```

## Technologies

| Part | Technology | Phase |
|---|---|---|
| API and engine | Go, `net/http` | 1 |
| Database | PostgreSQL, pgx, sqlc, goose | 1 |
| Features | Redis | 2 |
| Model | Python, XGBoost | 3 |
| Events | Redpanda / Kafka | 4 |
| AI retrieval | pgvector | 7 |
| Observability | OpenTelemetry, Prometheus, Grafana | 8 |

## Roadmap

```mermaid
flowchart LR
    F1[1 Foundation] --> F2[2 Risk] --> F3[3 ML] --> F4[4 Events] --> F5[5 Graph]
    F5 --> F6[6 Cases] --> F7[7 AI] --> F8[8 Observability] --> F9[9 Interface]
```

## Current status

*As of December 7, 2026.*

**Done**
- [x] API with `POST /v1/payments` and `GET /v1/payments/{id}`
- [x] Validation and idempotency with a concurrency test
- [x] PostgreSQL, migrations and sqlc
- [x] `/health` and `/ready`
- [x] Rules `HIGH_AMOUNT`, `HIGH_VELOCITY` and `NEW_DEVICE`
- [x] Rule engine and decision policy, tested in memory

**In progress**
- [ ] Connecting the risk engine to the payment API

**Not built yet**
- [ ] Risk decision in the API
- [ ] Redis, ML, events, graph, cases and AI
- [ ] Merchant authentication
- [ ] Interface

## Out of scope

- Moving money or talking to banks
- Storing card numbers or CVV
- Kubernetes and one microservice per feature
- Claiming effectiveness against real fraud based on synthetic data
