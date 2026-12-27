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
    PRIMARY KEY (practice,line,start_unit,end_unit)
);

CREATE TABLE refill_leases (
    lang TEXT PRIMARY KEY CHECK (lang IN ('en', 'ja')),
    owner TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);

CREATE TABLE pending_reviews (
    lang TEXT PRIMARY KEY CHECK (lang IN ('en','ja')),
    payload TEXT NOT NULL CHECK (json_valid(payload))
);

CREATE TABLE archived_reviews (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    lang TEXT NOT NULL CHECK (lang IN ('en','ja')),
    payload TEXT NOT NULL CHECK (json_valid(payload)),
    archived_at INTEGER NOT NULL
);

CREATE TABLE daily_call_budget (
    lang TEXT NOT NULL CHECK (lang IN ('en','ja')),
    utc_day TEXT NOT NULL,
    calls INTEGER NOT NULL CHECK (calls > 0),
    PRIMARY KEY (lang, utc_day)
);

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

CREATE TABLE practice_tasks (
    practice TEXT PRIMARY KEY REFERENCES practices(id) ON DELETE CASCADE,
    payload TEXT NOT NULL CHECK (json_valid(payload))
);

CREATE TABLE daily_plans (
    lang TEXT NOT NULL CHECK(lang IN ('en','ja')),
    day TEXT NOT NULL CHECK(length(day)=10),
    daily INTEGER NOT NULL CHECK(daily BETWEEN 0 AND 10),
    unread_limit INTEGER NOT NULL CHECK(unread_limit BETWEEN 1 AND 100),
    assignments TEXT NOT NULL CHECK(json_valid(assignments) AND json_type(assignments)='array'
        AND json_array_length(assignments)<=daily),
    published INTEGER NOT NULL DEFAULT 0 CHECK(published BETWEEN 0 AND json_array_length(assignments)),
    failures INTEGER NOT NULL DEFAULT 0 CHECK(failures IN (0,1)),
    PRIMARY KEY(lang, day)
);

-- An outbox, incoming events and ACKs all belong to one Firebase user.
-- No target is inferred for existing installations before the first sync.
CREATE TABLE relay_binding (
    singleton INTEGER PRIMARY KEY CHECK(singleton=1),
    project TEXT NOT NULL CHECK(length(project)>0),
    uid TEXT NOT NULL CHECK(length(uid)>0)
);

-- No row on ordinary installs. A restore inserts a paused row.
CREATE TABLE generation_recovery (
    singleton INTEGER PRIMARY KEY CHECK(singleton=1),
    resume_after TEXT CHECK(resume_after IS NULL OR length(resume_after)=10)
);
