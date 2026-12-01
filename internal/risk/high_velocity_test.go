package risk

import (
	"context"
	"testing"
)

func TestHighVelocityRule(t *testing.T) {
	rule := HighVelocityRule{MaxTransactions: 5}

	tests := []struct {
		name  string
		count int
		want  bool
	}{
		{"no previous payments", 0, false},
		{"below limit", 3, false},
		{"at limit", 5, false},
		{"above limit", 7, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := RiskInput{
				Features: FeatureSet{TransactionsLastMinute: tt.count},
			}

			reason, err := rule.Evaluate(context.Background(), input)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := reason != nil; got != tt.want {
				t.Fatalf("fired = %v, want %v", got, tt.want)
			}
			if tt.want && reason.Code != "HIGH_VELOCITY" {
				t.Errorf("code = %q, want HIGH_VELOCITY", reason.Code)
			}
		})
	}
}
