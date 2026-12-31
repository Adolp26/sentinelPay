-- +goose Up
ALTER TABLE payments ADD COLUMN device_id TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE payments DROP COLUMN device_id;
