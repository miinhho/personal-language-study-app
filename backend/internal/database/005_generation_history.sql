-- +goose Up
CREATE TABLE generation_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    lang TEXT NOT NULL CHECK (lang IN ('en','ja')),
    run_id TEXT NOT NULL,
    stage TEXT NOT NULL,
    payload TEXT NOT NULL,
    truncated INTEGER NOT NULL CHECK (truncated IN (0,1)),
    created_at INTEGER NOT NULL
);
CREATE INDEX generation_history_recent ON generation_history(lang,stage,id DESC);

-- +goose Down
DROP TABLE generation_history;
