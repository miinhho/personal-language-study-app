-- +goose Up
CREATE TABLE situations (
    id INTEGER PRIMARY KEY,
    category TEXT NOT NULL,
    description TEXT NOT NULL,
    UNIQUE(category, description)
);

CREATE TABLE practices (
    id TEXT PRIMARY KEY,
    lang TEXT NOT NULL CHECK(lang IN ('en','ja')),
    title TEXT NOT NULL,
    situation INTEGER NOT NULL REFERENCES situations,
    created_at INTEGER NOT NULL,
    fingerprint TEXT NOT NULL UNIQUE
);
CREATE INDEX practice_recency ON practices(lang, created_at DESC);

CREATE TABLE tags (
    practice TEXT NOT NULL REFERENCES practices,
    tag TEXT NOT NULL,
    PRIMARY KEY(practice, tag)
);

CREATE TABLE utterances (
    practice TEXT NOT NULL REFERENCES practices,
    line INTEGER NOT NULL,
    mine INTEGER NOT NULL,
    original TEXT NOT NULL,
    translation TEXT NOT NULL,
    reading TEXT NOT NULL,
    PRIMARY KEY(practice, line)
);

-- IDs refer to the separately built, read-only lexicon. The gloss is contextual.
CREATE TABLE usages (
    practice TEXT NOT NULL,
    line INTEGER NOT NULL,
    start_unit INTEGER NOT NULL,
    end_unit INTEGER NOT NULL CHECK(end_unit > start_unit),
    surface TEXT NOT NULL,
    lemma TEXT NOT NULL,
    sense TEXT NOT NULL,
    meaning TEXT NOT NULL,
    FOREIGN KEY(practice, line) REFERENCES utterances,
    PRIMARY KEY(practice, line, start_unit)
);
CREATE INDEX usages_by_sense ON usages(sense);

CREATE TABLE outbox (
    id TEXT PRIMARY KEY REFERENCES practices,
    payload TEXT NOT NULL CHECK(json_valid(payload)),
    created_at INTEGER NOT NULL,
    acked_at INTEGER,
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX unsent ON outbox(next_attempt) WHERE acked_at IS NULL;

-- Keep every immutable Android event, including folder/memory/progress snapshots.
CREATE TABLE events (
    id TEXT PRIMARY KEY,
    payload TEXT NOT NULL CHECK(json_valid(payload)),
    received_at INTEGER NOT NULL,
    kind TEXT AS (json_extract(payload, '$.kind')),
    lang TEXT AS (json_extract(payload, '$.lang')),
    occurred_at INTEGER AS (json_extract(payload, '$.at')),
    practice TEXT AS (json_extract(payload, '$.practiceId')),
    word TEXT AS (json_extract(payload, '$.wordId'))
);
CREATE INDEX event_practice ON events(practice, kind);
CREATE INDEX event_history ON events(lang, kind, occurred_at DESC);
CREATE INDEX event_word ON events(word, kind, occurred_at DESC);

-- +goose Down
DROP TABLE events;
DROP TABLE outbox;
DROP TABLE usages;
DROP TABLE utterances;
DROP TABLE tags;
DROP TABLE practices;
DROP TABLE situations;
