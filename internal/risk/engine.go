package risk

import (
	"context"
	"fmt"
)

type RuleEngine struct {
	rules []Rule
}

func NewRuleEngine(rules ...Rule) *RuleEngine {
	return &RuleEngine{rules: rules}
}

func (e *RuleEngine) Evaluate(ctx context.Context, input RiskInput) ([]RiskReason, error) {
	var reasons []RiskReason

	for _, rule := range e.rules {
		reason, err := rule.Evaluate(ctx, input)
		if err != nil {
			return nil, fmt.Errorf("rule %s evaluation failed: %w", rule.Name(), err)
		}
		if reason != nil {
			reasons = append(reasons, *reason)
		}
	}
	return reasons, nil
}
