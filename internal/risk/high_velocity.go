package risk

import "context"

var _ Rule = HighVelocityRule{}

// HighVelocityRule flags customers paying too often in a short time.
type HighVelocityRule struct {
	MaxTransactions int
}

func (r HighVelocityRule) Name() string {
	return "HIGH_VELOCITY"
}

func (r HighVelocityRule) Evaluate(_ context.Context, input RiskInput) (*RiskReason, error) {
	if input.Features.TransactionsLastMinute <= r.MaxTransactions {
		return nil, nil
	}

	return &RiskReason{
		Code:        r.Name(),
		Description: "Too many payments in a short time",
		Weight:      0.8,
	}, nil
}
