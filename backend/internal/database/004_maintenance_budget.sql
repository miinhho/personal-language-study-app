-- +goose Up
-- Only active maintenance cycles need a row. Daily call counts are never
-- cleared by a restart or a restored process lease.
CREATE TABLE maintenance_state (
    lang TEXT PRIMARY KEY CHECK (lang IN ('en','ja'))
);
CREATE TABLE daily_call_budget (
    lang TEXT NOT NULL CHECK (lang IN ('en','ja')),
    utc_day TEXT NOT NULL,
    calls INTEGER NOT NULL CHECK (calls > 0),
    PRIMARY KEY (lang, utc_day)
);

-- +goose Down
DROP TABLE daily_call_budget;
DROP TABLE maintenance_state;
