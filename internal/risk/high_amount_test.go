package risk

import (
	"context"
	"testing"

	"github.com/adolp26/sentinelpay/internal/payment"
)

func TestHighAmountRule(t *testing.T) {
	rule := HighAmountRule{Multiplier: 3}

	tests := []struct {
		name    string
		amount  int64
		average float64
		want    bool
	}{
		{"below limit", 29999, 10000, false},
		{"at limit", 30000, 10000, false},
		{"above limit", 30001, 10000, true},
		{"no history", 35000, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 1. prepare
			input := RiskInput{
				Payment:  payment.Payment{Amount: tt.amount},
				Features: FeatureSet{AverageAmount: tt.average},
			}

			// 2. execute
			reason, err := rule.Evaluate(context.Background(), input)

			// 3. verify
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := reason != nil; got != tt.want {
				t.Fatalf("fired = %v, want %v", got, tt.want)
			}
			if tt.want && reason.Code != "HIGH_AMOUNT" {
				t.Errorf("code = %q, want HIGH_AMOUNT", reason.Code)
			}
		})
	}
}
