package risk

import (
	"context"
	"testing"
)

func TestNewDeviceRule(t *testing.T) {
	rule := NewDeviceRule{}

	tests := []struct {
		name  string
		known bool
		want  bool
	}{
		{"known device", true, false},
		{"new device", false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := RiskInput{
				Features: FeatureSet{KnownDevice: tt.known},
			}

			reason, err := rule.Evaluate(context.Background(), input)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := reason != nil; got != tt.want {
				t.Fatalf("fired = %v, want %v", got, tt.want)
			}
			if tt.want && reason.Code != "NEW_DEVICE" {
				t.Errorf("code = %q, want NEW_DEVICE", reason.Code)
			}
		})
	}
}
