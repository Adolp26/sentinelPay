package risk

import (
	"math"
	"testing"
)

func TestDecisionPolicy_Decide(t *testing.T) {
	policy := DecisionPolicy{
		ReviewThreshold:  0.3,
		DeclineThreshold: 0.75,
	}

	tests := []struct {
		score float64
		want  Decision
	}{
		{0, DecisionApprove},
		{0.29, DecisionApprove},
		{0.3, DecisionReview},
		{0.74, DecisionReview},
		{0.75, DecisionDecline},
		{1.0, DecisionDecline},
	}

	for _, tt := range tests {
		got := policy.Decide(tt.score)
		if got != tt.want {
			t.Errorf("policy.Decide(%v) = %v, want %v", tt.score, got, tt.want)
		}
	}
}

func TestDecisionPolicy_Score(t *testing.T) {
	policy := DecisionPolicy{}

	tests := []struct {
		name    string
		weights []float64
		want    float64
	}{
		{"no reasons", nil, 0},
		{"one reason", []float64{0.6}, 0.6},
		{"two reasons", []float64{0.6, 0.3}, 0.72},
		{"three reasons", []float64{0.8, 0.6, 0.3}, 0.944},
	}

	for _, tt := range tests {
		var reasons []RiskReason
		for _, w := range tt.weights {
			reasons = append(reasons, RiskReason{Weight: w})
		}

		got := policy.Score(reasons)

		if math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("policy.Score(%v) = %v, want %v", tt.weights, got, tt.want)
		}
	}
}
