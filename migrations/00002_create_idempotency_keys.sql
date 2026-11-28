-- +goose Up
CREATE TABLE idempotency_keys (
    merchant_id  TEXT        NOT NULL,
    key          TEXT        NOT NULL,
    request_hash TEXT        NOT NULL,
    payment_id   UUID        NOT NULL REFERENCES payments (id) DEFERRABLE INITIALLY DEFERRED,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant_id, key)
);

-- +goose Down
DROP TABLE idempotency_keys;
