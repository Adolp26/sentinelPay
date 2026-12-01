package risk

import "context"

var _ Rule = HighAmountRule{}

// HighAmountRule flags payments far above the customer's average.
type HighAmountRule struct {
	Multiplier float64 // e.g. 3 means three times the average
}

func (r HighAmountRule) Name() string {
	return "HIGH_AMOUNT"
}

func (r HighAmountRule) Evaluate(_ context.Context, input RiskInput) (*RiskReason, error) {
	average := input.Features.AverageAmount
	if average <= 0 {
		// Without history there is nothing to compare against.
		return nil, nil
	}

	limit := average * r.Multiplier
	if float64(input.Payment.Amount) <= limit {
		return nil, nil
	}

	return &RiskReason{
		Code:        r.Name(),
		Description: "Payment amount is far above the customer's average",
		Weight:      0.6,
	}, nil
}
