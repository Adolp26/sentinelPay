# Architecture Decision Records

Each record explains one decision: the context, the options considered and the trade-offs accepted.

| # | Decision | Why | Consequence |
|---|---|---|---|
| 001 | Modular monolith in Go | Less operational complexity, faster iteration | Modules with clear boundaries, extractable later |
| 002 | LLM outside the critical path | Latency, cost, unpredictability, auditability | AI only investigates after the decision |
| 003 | PostgreSQL as the source of truth | Transactions, integrity, relational queries | Redis holds only cache and features |
| 004 | Kafka/Redpanda for asynchronous work | Decoupling | Requires idempotent consumers, retries and an outbox |
| 005 | XGBoost as the first model | Strong baseline for tabular data | More complex models need justification |
| 006 | Structured evidence for AI | Fewer hallucinations, easier auditing | Reports reference real records |
| [007](007-rule-scoring.md) | Noisy-OR rule scoring | Summing inflates; the maximum ignores combinations | Assumes independent signals; the model corrects it later |

Records 001 to 006 are summarized here; 007 is the first with a full write-up.
