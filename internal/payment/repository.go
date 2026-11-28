package payment

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound             = errors.New("payment not found")
	ErrIdempotencyKeyReused = errors.New("idempotency key reused with a different request")
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, p *Payment) error {
	const query = `
		INSERT INTO payments (id, merchant_id, customer_id, amount, currency, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING created_at`

	err := r.pool.QueryRow(ctx, query,
		p.ID, p.MerchantID, p.CustomerID, p.Amount, p.Currency, p.Status,
	).Scan(&p.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert payment: %w", err)
	}
	return nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (Payment, error) {
	const query = `
		SELECT id, merchant_id, customer_id, amount, currency, status, created_at
		FROM payments
		WHERE id = $1`

	if uuid.Validate(id) != nil {
		return Payment{}, ErrNotFound
	}

	var p Payment
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&p.ID, &p.MerchantID, &p.CustomerID, &p.Amount, &p.Currency, &p.Status, &p.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Payment{}, ErrNotFound
	}
	if err != nil {
		return Payment{}, fmt.Errorf("get payment: %w", err)
	}
	return p, nil
}

func (r *Repository) CreateIdempotent(ctx context.Context, key, requestHash string, p *Payment) (created bool, err error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	const insertKey = `
		INSERT INTO idempotency_keys (merchant_id, key, request_hash, payment_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (merchant_id, key) DO NOTHING
		RETURNING payment_id`

	var paymentID string
	err = tx.QueryRow(ctx, insertKey, p.MerchantID, key, requestHash, p.ID).Scan(&paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Key already exists: this is a retry.
		if err := replay(ctx, tx, key, requestHash, p); err != nil {
			return false, err
		}
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("insert idempotency key: %w", err)
	}

	const insertPayment = `
		INSERT INTO payments (id, merchant_id, customer_id, amount, currency, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING created_at`

	err = tx.QueryRow(ctx, insertPayment,
		p.ID, p.MerchantID, p.CustomerID, p.Amount, p.Currency, p.Status,
	).Scan(&p.CreatedAt)
	if err != nil {
		return false, fmt.Errorf("insert payment: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	return true, nil
}

func replay(ctx context.Context, tx pgx.Tx, key, requestHash string, p *Payment) error {
	const selectKey = `
		SELECT request_hash, payment_id
		FROM idempotency_keys
		WHERE merchant_id = $1 AND key = $2`

	var storedHash, paymentID string
	if err := tx.QueryRow(ctx, selectKey, p.MerchantID, key).Scan(&storedHash, &paymentID); err != nil {
		return fmt.Errorf("select idempotency key: %w", err)
	}
	if storedHash != requestHash {
		return ErrIdempotencyKeyReused
	}

	const selectPayment = `
		SELECT id, merchant_id, customer_id, amount, currency, status, created_at
		FROM payments
		WHERE id = $1`

	err := tx.QueryRow(ctx, selectPayment, paymentID).Scan(
		&p.ID, &p.MerchantID, &p.CustomerID, &p.Amount, &p.Currency, &p.Status, &p.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("select original payment: %w", err)
	}
	return nil
}
