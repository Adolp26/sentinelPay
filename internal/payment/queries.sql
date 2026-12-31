-- name: InsertIdempotencyKey :one
INSERT INTO idempotency_keys (merchant_id, key, request_hash, payment_id)
VALUES ($1, $2, $3, $4)
ON CONFLICT (merchant_id, key) DO NOTHING
RETURNING payment_id;

-- name: GetIdempotencyKey :one
SELECT request_hash, payment_id
FROM idempotency_keys
WHERE merchant_id = $1 AND key = $2;

-- name: InsertPayment :one
INSERT INTO payments (id, merchant_id, customer_id, amount, currency, status, device_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING created_at;

-- name: GetPayment :one
SELECT id, merchant_id, customer_id, amount, currency, status, created_at, device_id
FROM payments
WHERE id = $1;
