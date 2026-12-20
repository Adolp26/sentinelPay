// Package features keeps each customer's recent behaviour in Redis and turns
// it into the FeatureSet the risk rules read.
package features

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/adolp26/sentinelpay/internal/payment"
	"github.com/adolp26/sentinelpay/internal/risk"
)

const (
	paymentsWindow = time.Minute

	paymentsTTL = 2 * time.Minute
	devicesTTL  = 90 * 24 * time.Hour
	amountTTL   = 30 * 24 * time.Hour
)

// FeatureStore reads and updates customer features in Redis.
type FeatureStore struct {
	rdb *redis.Client
}

func NewFeatureStore(rdb *redis.Client) *FeatureStore {
	return &FeatureStore{rdb: rdb}
}

func amountKey(customerID string) string {
	return "customer:" + customerID + ":amount"
}

func paymentsKey(customerID string) string {
	return "customer:" + customerID + ":payments"
}

func devicesKey(customerID string) string {
	return "customer:" + customerID + ":devices"
}

// Load returns what is known about the customer before the current payment.
// A customer with no history gets zero values and an unknown device.
func (s *FeatureStore) Load(ctx context.Context, customerID, deviceID string, now time.Time) (risk.FeatureSet, error) {
	windowStart := now.Add(-paymentsWindow).UnixMilli()

	pipe := s.rdb.TxPipeline()
	amount := pipe.HGetAll(ctx, amountKey(customerID))
	pipe.ZRemRangeByScore(ctx, paymentsKey(customerID), "-inf", "("+strconv.FormatInt(windowStart, 10))
	recent := pipe.ZCard(ctx, paymentsKey(customerID))
	var known *redis.BoolCmd
	if deviceID != "" {
		known = pipe.SIsMember(ctx, devicesKey(customerID), deviceID)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return risk.FeatureSet{}, fmt.Errorf("load features: %w", err)
	}

	average, err := averageAmount(amount.Val())
	if err != nil {
		return risk.FeatureSet{}, err
	}

	return risk.FeatureSet{
		AverageAmount:          average,
		TransactionsLastMinute: int(recent.Val()),
		KnownDevice:            known != nil && known.Val(),
	}, nil
}

// Record adds the payment to the customer's history. Call it after the
// decision, so the payment never counts toward its own evaluation.
func (s *FeatureStore) Record(ctx context.Context, p payment.Payment, deviceID string, now time.Time) error {
	pipe := s.rdb.TxPipeline()

	pipe.HIncrBy(ctx, amountKey(p.CustomerID), "sum", p.Amount)
	pipe.HIncrBy(ctx, amountKey(p.CustomerID), "count", 1)
	pipe.Expire(ctx, amountKey(p.CustomerID), amountTTL)

	pipe.ZAdd(ctx, paymentsKey(p.CustomerID), redis.Z{Score: float64(now.UnixMilli()), Member: p.ID})
	pipe.Expire(ctx, paymentsKey(p.CustomerID), paymentsTTL)

	if deviceID != "" {
		pipe.SAdd(ctx, devicesKey(p.CustomerID), deviceID)
		pipe.Expire(ctx, devicesKey(p.CustomerID), devicesTTL)
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("record features: %w", err)
	}
	return nil
}

// averageAmount turns the stored sum and count into an average.
// With no history it returns 0, which HIGH_AMOUNT treats as "no baseline".
func averageAmount(fields map[string]string) (float64, error) {
	if fields["count"] == "" {
		return 0, nil
	}
	count, err := strconv.ParseInt(fields["count"], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount count: %w", err)
	}
	if count == 0 {
		return 0, nil
	}
	sum, err := strconv.ParseInt(fields["sum"], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount sum: %w", err)
	}
	return float64(sum) / float64(count), nil
}
