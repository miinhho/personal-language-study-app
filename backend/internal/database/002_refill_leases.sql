-- +goose Up
-- A crashed scheduler must not prevent the next replenishment.
CREATE TABLE refill_leases (
    lang TEXT PRIMARY KEY CHECK (lang IN ('en', 'ja')),
    owner TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);

-- +goose Down
DROP TABLE refill_leases;
