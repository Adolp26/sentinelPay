package payment

import (
	"context"
	"errors"
	"fmt"

	"github.com/adolp26/sentinelpay/internal/payment/paymentdb"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound             = errors.New("payment not found")
	ErrIdempotencyKeyReused = errors.New("idempotency key reused with a different request")
)

type Repository struct {
	pool    *pgxpool.Pool
	queries *paymentdb.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: paymentdb.New(pool)}
}

func (r *Repository) GetByID(ctx context.Context, id string) (Payment, error) {
	if uuid.Validate(id) != nil {
		return Payment{}, ErrNotFound
	}

	row, err := r.queries.GetPayment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Payment{}, ErrNotFound
	}
	if err != nil {
		return Payment{}, fmt.Errorf("get payment: %w", err)
	}
	return toPayment(row), nil
}

func (r *Repository) CreateIdempotent(ctx context.Context, key, requestHash string, p *Payment) (created bool, err error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	q := r.queries.WithTx(tx)

	_, err = q.InsertIdempotencyKey(ctx, paymentdb.InsertIdempotencyKeyParams{
		MerchantID:  p.MerchantID,
		Key:         key,
		RequestHash: requestHash,
		PaymentID:   p.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Key already exists: this is a retry.
		return false, replay(ctx, q, key, requestHash, p)
	}
	if err != nil {
		return false, fmt.Errorf("insert idempotency key: %w", err)
	}

	p.CreatedAt, err = q.InsertPayment(ctx, paymentdb.InsertPaymentParams{
		ID:         p.ID,
		MerchantID: p.MerchantID,
		CustomerID: p.CustomerID,
		Amount:     p.Amount,
		Currency:   p.Currency,
		Status:     string(p.Status),
		DeviceID:   p.DeviceID,
	})
	if err != nil {
		return false, fmt.Errorf("insert payment: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	return true, nil
}

func replay(ctx context.Context, q *paymentdb.Queries, key, requestHash string, p *Payment) error {
	stored, err := q.GetIdempotencyKey(ctx, paymentdb.GetIdempotencyKeyParams{
		MerchantID: p.MerchantID,
		Key:        key,
	})
	if err != nil {
		return fmt.Errorf("get idempotency key: %w", err)
	}
	if stored.RequestHash != requestHash {
		return ErrIdempotencyKeyReused
	}

	row, err := q.GetPayment(ctx, stored.PaymentID)
	if err != nil {
		return fmt.Errorf("get original payment: %w", err)
	}
	*p = toPayment(row)
	return nil
}

func toPayment(row paymentdb.Payment) Payment {
	return Payment{
		ID:         row.ID,
		MerchantID: row.MerchantID,
		CustomerID: row.CustomerID,
		Amount:     row.Amount,
		Currency:   row.Currency,
		DeviceID:   row.DeviceID,
		Status:     Status(row.Status),
		CreatedAt:  row.CreatedAt,
	}
}
