package risk

// DecisionPolicy turns rule reasons into a final decision based on thresholds.
type DecisionPolicy struct {
	ReviewThreshold  float64
	DeclineThreshold float64
}

func (p DecisionPolicy) Score(reasons []RiskReason) float64 {
	notFraud := 1.0

	for _, reason := range reasons {
		notFraud *= 1 - reason.Weight
	}
	return 1 - notFraud
}

func (p DecisionPolicy) Decide(score float64) Decision {
	if score >= p.DeclineThreshold {
		return DecisionDecline
	}
	if score >= p.ReviewThreshold {
		return DecisionReview
	}
	return DecisionApprove
}
