-- +goose Up
-- Contextual selections are separate from dictionary usages.
CREATE TABLE chunks (
    practice TEXT NOT NULL,
    line INTEGER NOT NULL,
    start_unit INTEGER NOT NULL,
    end_unit INTEGER NOT NULL CHECK (end_unit > start_unit),
    surface TEXT NOT NULL,
    lemma TEXT NOT NULL,
    sense TEXT NOT NULL,
    meaning TEXT NOT NULL,
    FOREIGN KEY (practice,line) REFERENCES utterances(practice,line),
    PRIMARY KEY (practice,line,start_unit)
);

-- +goose Down
DROP TABLE chunks;
