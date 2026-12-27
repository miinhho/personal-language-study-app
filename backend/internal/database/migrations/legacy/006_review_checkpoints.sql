-- +goose Up
CREATE TABLE review_checkpoints (
    lang TEXT NOT NULL REFERENCES pending_reviews(lang) ON DELETE CASCADE,
    stage TEXT NOT NULL CHECK (stage IN ('editor','lexical')),
    digest TEXT NOT NULL CHECK (length(digest)=64),
    response TEXT NOT NULL CHECK (json_valid(response)),
    PRIMARY KEY (lang,stage)
);

-- +goose Down
DROP TABLE review_checkpoints;
