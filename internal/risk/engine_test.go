package risk

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeRule struct {
	name   string
	reason *RiskReason
	err    error
}

func (f fakeRule) Name() string {
	return f.name
}

func (f fakeRule) Evaluate(_ context.Context, _ RiskInput) (*RiskReason, error) {
	return f.reason, f.err
}

func TestRuleEngine_CollectsReasonsInOrder(t *testing.T) {
	engine := NewRuleEngine(
		fakeRule{name: "A", reason: &RiskReason{Code: "A"}},
		fakeRule{name: "B"},
		fakeRule{name: "C", reason: &RiskReason{Code: "C"}},
	)

	reasons, err := engine.Evaluate(context.Background(), RiskInput{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(reasons) != 2 {
		t.Fatalf("expected 2 reasons, got %d", len(reasons))
	}

	if reasons[0].Code != "A" || reasons[1].Code != "C" {
		t.Errorf("expected reasons in order A, C, got %v", reasons)
	}
}

func TestRuleEngine_NoRules(t *testing.T) {
	reasons, err := NewRuleEngine().Evaluate(context.Background(), RiskInput{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(reasons) != 0 {
		t.Errorf("expected no reasons, got %v", reasons)
	}
}

func TestRuleEngine_NoRuleFires(t *testing.T) {
	engine := NewRuleEngine(
		fakeRule{name: "A"},
		fakeRule{name: "B"},
	)

	reasons, err := engine.Evaluate(context.Background(), RiskInput{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(reasons) != 0 {
		t.Errorf("expected no reasons, got %v", reasons)
	}
}

func TestRuleEngine_StopsOnError(t *testing.T) {
	engine := NewRuleEngine(
		fakeRule{name: "A", reason: &RiskReason{Code: "A"}},
		fakeRule{name: "B", err: errors.New("boom")},
		fakeRule{name: "C", reason: &RiskReason{Code: "C"}},
	)

	reasons, err := engine.Evaluate(context.Background(), RiskInput{})
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "B") {
		t.Errorf("error should name the rule B, got %q", err)
	}
	if reasons != nil {
		t.Errorf("expected no reasons on error, got %v", reasons)
	}
}
