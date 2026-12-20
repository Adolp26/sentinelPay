package features

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/adolp26/sentinelpay/internal/payment"
	"github.com/adolp26/sentinelpay/internal/platform/cache"
	"github.com/adolp26/sentinelpay/internal/risk"
)

// testNow is fixed so the one-minute window never depends on the real clock.
var testNow = time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

// newTestStore returns a store and a random customer, so tests never share data.
func newTestStore(t *testing.T) (*FeatureStore, string) {
	t.Helper()

	url := os.Getenv("REDIS_URL")
	if url == "" {
		t.Skip("REDIS_URL not set; skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rdb, err := cache.NewRedisClient(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	customerID := "test-" + uuid.NewString()
	t.Cleanup(func() {
		rdb.Del(context.Background(), amountKey(customerID), paymentsKey(customerID), devicesKey(customerID))
		_ = rdb.Close()
	})

	return NewFeatureStore(rdb), customerID
}

func record(t *testing.T, s *FeatureStore, customerID string, amount int64, deviceID string, at time.Time) {
	t.Helper()

	p := payment.Payment{ID: uuid.NewString(), CustomerID: customerID, Amount: amount}
	if err := s.Record(context.Background(), p, deviceID, at); err != nil {
		t.Fatalf("Record: %v", err)
	}
}

func load(t *testing.T, s *FeatureStore, customerID, deviceID string, at time.Time) risk.FeatureSet {
	t.Helper()

	got, err := s.Load(context.Background(), customerID, deviceID, at)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return got
}

func TestFeatureStore_NoHistory(t *testing.T) {
	s, customer := newTestStore(t)

	got := load(t, s, customer, "phone", testNow)

	if want := (risk.FeatureSet{}); got != want {
		t.Errorf("features = %+v, want %+v", got, want)
	}
}

func TestFeatureStore_RecordThenLoad(t *testing.T) {
	s, customer := newTestStore(t)

	record(t, s, customer, 10000, "phone", testNow.Add(-10*time.Second))
	record(t, s, customer, 20000, "phone", testNow.Add(-5*time.Second))

	got := load(t, s, customer, "phone", testNow)

	want := risk.FeatureSet{AverageAmount: 15000, TransactionsLastMinute: 2, KnownDevice: true}
	if got != want {
		t.Errorf("features = %+v, want %+v", got, want)
	}
}

func TestFeatureStore_PaymentsWindow(t *testing.T) {
	tests := []struct {
		name string
		age  time.Duration
		want int
	}{
		{"59 seconds ago", 59 * time.Second, 1},
		{"exactly one minute ago", 60 * time.Second, 1},
		{"61 seconds ago", 61 * time.Second, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, customer := newTestStore(t)
			record(t, s, customer, 10000, "phone", testNow.Add(-tt.age))

			got := load(t, s, customer, "phone", testNow)

			if got.TransactionsLastMinute != tt.want {
				t.Errorf("transactions = %d, want %d", got.TransactionsLastMinute, tt.want)
			}
			// Leaving the window must not erase the rest of the history.
			if got.AverageAmount != 10000 || !got.KnownDevice {
				t.Errorf("average and device must survive the window, got %+v", got)
			}
		})
	}
}

func TestFeatureStore_KnownDevice(t *testing.T) {
	tests := []struct {
		name     string
		recorded string
		current  string
		want     bool
	}{
		{"same device", "phone", "phone", true},
		{"different device", "phone", "laptop", false},
		{"no device informed", "", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, customer := newTestStore(t)
			record(t, s, customer, 10000, tt.recorded, testNow)

			if got := load(t, s, customer, tt.current, testNow).KnownDevice; got != tt.want {
				t.Errorf("known device = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFeatureStore_CustomersAreIsolated(t *testing.T) {
	s, customer := newTestStore(t)
	record(t, s, customer, 10000, "phone", testNow)

	got := load(t, s, "test-"+uuid.NewString(), "phone", testNow)

	if want := (risk.FeatureSet{}); got != want {
		t.Errorf("another customer's features = %+v, want %+v", got, want)
	}
}

func TestFeatureStore_KeysExpire(t *testing.T) {
	s, customer := newTestStore(t)
	record(t, s, customer, 10000, "phone", testNow)

	for _, key := range []string{amountKey(customer), paymentsKey(customer), devicesKey(customer)} {
		ttl, err := s.rdb.TTL(context.Background(), key).Result()
		if err != nil {
			t.Fatalf("TTL(%s): %v", key, err)
		}
		if ttl <= 0 {
			t.Errorf("key %s has no expiration", key)
		}
	}
}
