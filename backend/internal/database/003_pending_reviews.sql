-- +goose Up
-- A generated group survives a failed review or a scheduler restart.
CREATE TABLE pending_reviews (
    lang TEXT PRIMARY KEY CHECK (lang IN ('en','ja')),
    payload TEXT NOT NULL CHECK (json_valid(payload))
);

-- +goose Down
DROP TABLE pending_reviews;
