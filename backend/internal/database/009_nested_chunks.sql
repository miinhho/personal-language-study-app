-- +goose Up
-- A shorter and longer contextual selection can begin at the same offset.
CREATE TABLE nested_chunks (
    practice TEXT NOT NULL,
    line INTEGER NOT NULL,
    start_unit INTEGER NOT NULL,
    end_unit INTEGER NOT NULL CHECK (end_unit > start_unit),
    surface TEXT NOT NULL,
    lemma TEXT NOT NULL,
    sense TEXT NOT NULL,
    meaning TEXT NOT NULL,
    FOREIGN KEY (practice,line) REFERENCES utterances(practice,line),
    PRIMARY KEY (practice,line,start_unit,end_unit)
);
INSERT INTO nested_chunks SELECT * FROM chunks;
DROP TABLE chunks;
ALTER TABLE nested_chunks RENAME TO chunks;

-- +goose Down
-- Refuse the downgrade if nested selections share a start, preserving data.
CREATE TABLE old_chunks (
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
INSERT INTO old_chunks SELECT * FROM chunks;
DROP TABLE chunks;
ALTER TABLE old_chunks RENAME TO chunks;
