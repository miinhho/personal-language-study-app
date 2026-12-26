-- +goose Up
CREATE TABLE listener_checkpoints (
    lang TEXT NOT NULL REFERENCES pending_reviews(lang) ON DELETE CASCADE,
    stage TEXT NOT NULL CHECK (stage IN ('editor','lexical','approved','coverage','annotations','listener','annotation_review')),
    digest TEXT NOT NULL CHECK (length(digest)=64),
    response TEXT NOT NULL CHECK (json_valid(response)),
    PRIMARY KEY (lang,stage)
);
INSERT INTO listener_checkpoints SELECT * FROM review_checkpoints;
DROP TABLE review_checkpoints;
ALTER TABLE listener_checkpoints RENAME TO review_checkpoints;

-- +goose Down
-- Refuse a downgrade while a newer checkpoint would be lost.
CREATE TABLE previous_checkpoints (
    lang TEXT NOT NULL REFERENCES pending_reviews(lang) ON DELETE CASCADE,
    stage TEXT NOT NULL CHECK (stage IN ('editor','lexical','approved','coverage','annotations')),
    digest TEXT NOT NULL CHECK (length(digest)=64),
    response TEXT NOT NULL CHECK (json_valid(response)),
    PRIMARY KEY (lang,stage)
);
INSERT INTO previous_checkpoints SELECT * FROM review_checkpoints;
DROP TABLE review_checkpoints;
ALTER TABLE previous_checkpoints RENAME TO review_checkpoints;
