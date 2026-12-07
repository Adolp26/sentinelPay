package risk

import (
	"context"
	"math"
	"testing"

	"github.com/adolp26/sentinelpay/internal/payment"
)

// assess runs the real rules, engine and policy together, as production will.
func assess(t *testing.T, input RiskInput) (Decision, float64) {
	t.Helper()

	engine := NewRuleEngine(
		HighAmountRule{Multiplier: 3},
		HighVelocityRule{MaxTransactions: 5},
		NewDeviceRule{},
	)

	policy := DecisionPolicy{
		ReviewThreshold:  0.30,
		DeclineThreshold: 0.75,
	}

	reasons, err := engine.Evaluate(context.Background(), input)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}

	score := policy.Score(reasons)
	return policy.Decide(score), score
}

func TestScenarios(t *testing.T) {
	const anaAverage = 10000 // R$ 100.00 in cents

	tests := []struct {
		name      string
		amount    int64
		average   float64
		recent    int
		known     bool
		wantScore float64
		want      Decision
	}{
		{"ordinary purchase", 8000, anaAverage, 0, true, 0, DecisionApprove},
		{"fridge on known device", 300000, anaAverage, 0, true, 0.6, DecisionReview},
		{"fridge on new device", 300000, anaAverage, 0, false, 0.72, DecisionReview},
		{"fraud burst", 90000, anaAverage, 8, false, 0.944, DecisionDecline},
		// A first small purchase on a new device goes to REVIEW: NEW_DEVICE (0.3)
		// sits exactly on the review threshold. Known calibration issue, kept
		// visible here until weights or thresholds are tuned.
		{"new customer, small purchase", 5000, 0, 0, false, 0.3, DecisionReview},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := RiskInput{
				Payment: payment.Payment{Amount: tt.amount},
				Features: FeatureSet{
					AverageAmount:          tt.average,
					TransactionsLastMinute: tt.recent,
					KnownDevice:            tt.known,
				},
			}

			got, score := assess(t, input)

			if math.Abs(score-tt.wantScore) > 1e-9 {
				t.Errorf("score = %v, want %v", score, tt.wantScore)
			}
			if got != tt.want {
				t.Errorf("decision = %s, want %s", got, tt.want)
			}
		})
	}
}
