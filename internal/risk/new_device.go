package risk

import (
	"context"
)

var _ Rule = NewDeviceRule{}

type NewDeviceRule struct{}

func (r NewDeviceRule) Name() string {
	return "NEW_DEVICE"
}

func (r NewDeviceRule) Evaluate(ctx context.Context, input RiskInput) (*RiskReason, error) {
	if !input.Features.KnownDevice {
		return &RiskReason{
			Code:        r.Name(),
			Description: "Payment initiated from a new device",
			Weight:      0.25,
		}, nil
	}
	return nil, nil
}
