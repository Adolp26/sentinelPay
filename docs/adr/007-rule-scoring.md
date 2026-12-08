# ADR-007: Combining rule weights into a risk score

- **Status:** Accepted, implemented in `internal/risk/policy.go`
- **Date:** 2026-12-04, revised 2026-12-07

## Context

Every rule that fires returns a reason with a **weight** between 0 and 1. The decision policy must turn that list into a single **score** between 0 and 1, which is then compared with two thresholds: 0.30 for REVIEW and 0.75 for DECLINE.

There is no labeled fraud data yet, so the formula has to work **without learning**.

## Options

**Sum the weights, capped at 1.** Several signals raise the score, but weak signals add up to a strong accusation, and the cap at 1 stops telling severe cases apart.

**Take the highest weight.** Never inflates, but ignores combinations: ten weak signals are worth as much as one.

**Combine them as independent probabilities (noisy-OR).** Chosen.

```
score = 1 - (1 - w1) * (1 - w2) * ...
```

Each weight is treated as the probability that its signal indicates fraud. The score is the probability that **at least one** signal is right. Equivalently: multiply the chances that each signal is wrong, and take the complement.

- More signals raise the score.
- Each extra signal raises it **less** than the previous one, because it removes a share of what is left.
- The score never exceeds 1, with no artificial cap.

## Comparison

Weights: `HIGH_AMOUNT` 0.6, `HIGH_VELOCITY` 0.8, `NEW_DEVICE` 0.25.

| Reasons | Sum | Max | Noisy-OR |
|---|---|---|---|
| High amount + new device | 0.85 DECLINE | 0.60 REVIEW | **0.70 REVIEW** |
| Velocity + high amount | 1.00 DECLINE | 0.80 DECLINE | **0.92 DECLINE** |
| All three | 1.00 DECLINE | 0.80 DECLINE | **0.94 DECLINE** |
| New device alone | 0.25 APPROVE | 0.25 APPROVE | **0.25 APPROVE** |

## Revision: `NEW_DEVICE` weight (2026-12-07)

The end-to-end scenario test showed that with `NEW_DEVICE` at 0.3, a new device **alone** landed exactly on the review threshold. Every first purchase of a new customer, and every customer who changed phones, would go to an analyst.

The weight was lowered to **0.25**. Alone, it stays below the threshold; combined with another signal, it still counts.

Rejected alternatives:
- **Skip the rule when there is no history:** fixes new customers, but not existing customers on a new phone.
- **Raise the review threshold:** affects every rule, while the problem was a single weight.

Accepted risk: a fraudster's brand-new account making a small purchase is approved. Account age rules and the fraud graph (phase 5) are meant to cover it.

## Consequences

- **Correlated signals count slightly twice.** A high amount and a new device often appear together in real fraud, and the formula treats them as independent.
- **Weights are guesses.** They behave like probabilities but are not calibrated.
- **The ML model (phase 3)** will learn weights and interactions from data. This formula remains the fallback when the model is unavailable and the explanation layer of each decision.
- **Mandatory blocks**, such as a card on a confirmed fraud list, must not depend on the score. They are left for a future decision.

## Revisit when

- Labeled data exists to compare formulas.
- Analysts report many false positives from combined weak signals.
- The model score is integrated into the decision.
