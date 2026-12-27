-- +goose Up
-- Preserve old drafts for inspection before retiring their review protocol.
CREATE TABLE archived_reviews (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    lang TEXT NOT NULL CHECK (lang IN ('en','ja')),
    payload TEXT NOT NULL CHECK (json_valid(payload)),
    archived_at INTEGER NOT NULL
);
INSERT INTO archived_reviews(lang,payload,archived_at)
    SELECT lang,payload,CAST(strftime('%s','now') AS INTEGER)*1000 FROM pending_reviews;
DELETE FROM pending_reviews;
DROP TABLE review_checkpoints;
DELETE FROM refill_leases;

-- +goose Down
CREATE TABLE review_checkpoints (
    lang TEXT NOT NULL REFERENCES pending_reviews(lang) ON DELETE CASCADE,
    stage TEXT NOT NULL CHECK (stage IN ('editor','lexical','approved','coverage','annotations','listener','annotation_review')),
    digest TEXT NOT NULL CHECK (length(digest)=64),
    response TEXT NOT NULL CHECK (json_valid(response)),
    PRIMARY KEY (lang,stage)
);
-- Refuse a downgrade if current pending work conflicts with the archive.
INSERT INTO pending_reviews(lang,payload) SELECT lang,payload FROM archived_reviews;
DROP TABLE archived_reviews;
