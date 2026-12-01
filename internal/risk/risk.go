package risk

import (
	"context"

	"github.com/adolp26/sentinelpay/internal/payment"
)

// Decision represents the outcome of a risk evaluation.
type Decision string

const (
	DecisionApprove Decision = "APPROVE"
	DecisionReview  Decision = "REVIEW"
	DecisionDecline Decision = "DECLINE"
)

// FeatureSet holds what we know about the customer before the payment.
type FeatureSet struct {
	AverageAmount float64 // average payment amount over the last 30 days, in minor units (cents)
}

// RiskInput is everything a rule needs to evaluate a payment.
type RiskInput struct {
	Payment  payment.Payment
	Features FeatureSet
}

// RiskReason explains why a payment looks suspicious.
type RiskReason struct {
	Code        string
	Description string
	Weight      float64 // from 0 to 1
}

// Rule evaluates a payment. It returns nil when nothing suspicious is found.
type Rule interface {
	Name() string
	Evaluate(ctx context.Context, input RiskInput) (*RiskReason, error)
}
