package payment

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func newPaymentFor(merchantID string) Payment {
	p := validPayment()
	p.ID = uuid.NewString()
	p.MerchantID = merchantID
	return p
}

func TestCreateIdempotent_RetryReturnsOriginal(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	merchant, key := uuid.NewString(), uuid.NewString()

	first := newPaymentFor(merchant)
	created, err := repo.CreateIdempotent(ctx, key, "hash-a", &first)
	if err != nil || !created {
		t.Fatalf("first call: created=%v err=%v", created, err)
	}

	retry := newPaymentFor(merchant)
	created, err = repo.CreateIdempotent(ctx, key, "hash-a", &retry)
	if err != nil || created {
		t.Fatalf("retry: created=%v err=%v", created, err)
	}
	if retry.ID != first.ID || !retry.CreatedAt.Equal(first.CreatedAt) {
		t.Errorf("retry returned %s, want original %s", retry.ID, first.ID)
	}
}

func TestCreateIdempotent_DifferentHashIsRejected(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	merchant, key := uuid.NewString(), uuid.NewString()

	p := newPaymentFor(merchant)
	if _, err := repo.CreateIdempotent(ctx, key, "hash-a", &p); err != nil {
		t.Fatalf("first call: %v", err)
	}

	other := newPaymentFor(merchant)
	_, err := repo.CreateIdempotent(ctx, key, "hash-b", &other)
	if !errors.Is(err, ErrIdempotencyKeyReused) {
		t.Errorf("error = %v, want ErrIdempotencyKeyReused", err)
	}
}

func TestCreateIdempotent_SameKeyOtherMerchant(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	key := uuid.NewString()

	a := newPaymentFor(uuid.NewString())
	b := newPaymentFor(uuid.NewString())

	createdA, errA := repo.CreateIdempotent(ctx, key, "hash", &a)
	createdB, errB := repo.CreateIdempotent(ctx, key, "hash", &b)
	if errA != nil || errB != nil || !createdA || !createdB {
		t.Fatalf("a: created=%v err=%v / b: created=%v err=%v", createdA, errA, createdB, errB)
	}
	if a.ID == b.ID {
		t.Error("different merchants must not share a payment")
	}
}

func TestCreateIdempotent_Concurrent(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	merchant, key := uuid.NewString(), uuid.NewString()

	const n = 10
	var (
		wg      sync.WaitGroup
		ids     = make([]string, n)
		created = make([]bool, n)
		errs    = make([]error, n)
	)

	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := newPaymentFor(merchant)
			created[i], errs[i] = repo.CreateIdempotent(ctx, key, "hash", &p)
			ids[i] = p.ID
		}()
	}
	wg.Wait()

	createdCount := 0
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("goroutine %d: %v", i, errs[i])
		}
		if created[i] {
			createdCount++
		}
		if ids[i] != ids[0] {
			t.Errorf("goroutine %d got %s, want %s", i, ids[i], ids[0])
		}
	}
	if createdCount != 1 {
		t.Errorf("created %d payments, want exactly 1", createdCount)
	}

	var rows int
	if err := repo.pool.QueryRow(ctx, "SELECT count(*) FROM payments WHERE merchant_id = $1", merchant).Scan(&rows); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rows != 1 {
		t.Errorf("payments in database = %d, want 1", rows)
	}
}
