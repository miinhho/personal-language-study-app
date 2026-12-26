-- +goose Up
-- Preserve existing review checkpoints while allowing independent annotation
-- stages for the same pending group.
CREATE TABLE expanded_checkpoints (
    lang TEXT NOT NULL REFERENCES pending_reviews(lang) ON DELETE CASCADE,
    stage TEXT NOT NULL CHECK (stage IN ('editor','lexical','approved','coverage','annotations')),
    digest TEXT NOT NULL CHECK (length(digest)=64),
    response TEXT NOT NULL CHECK (json_valid(response)),
    PRIMARY KEY (lang,stage)
);
INSERT INTO expanded_checkpoints SELECT * FROM review_checkpoints;
DROP TABLE review_checkpoints;
ALTER TABLE expanded_checkpoints RENAME TO review_checkpoints;

-- +goose Down
-- Fail if annotation checkpoints remain, rather than silently discard them.
CREATE TABLE old_checkpoints (
    lang TEXT NOT NULL REFERENCES pending_reviews(lang) ON DELETE CASCADE,
    stage TEXT NOT NULL CHECK (stage IN ('editor','lexical')),
    digest TEXT NOT NULL CHECK (length(digest)=64),
    response TEXT NOT NULL CHECK (json_valid(response)),
    PRIMARY KEY (lang,stage)
);
INSERT INTO old_checkpoints SELECT * FROM review_checkpoints;
DROP TABLE review_checkpoints;
ALTER TABLE old_checkpoints RENAME TO review_checkpoints;
