-- +goose Up

CREATE INDEX event_stream ON events(json_extract(payload,'$.stream'));
CREATE INDEX event_collection ON events(
    lang, json_extract(payload,'$.source.usage.lemma'), json_extract(payload,'$.source.usage.sense')
) WHERE kind='collect';

-- Only out-of-order batches need to retain the original body. An applied
-- batch keeps its digest for retries, even when it had no restorable events.
CREATE TABLE uplink_batches (
    stream TEXT NOT NULL,
    batch_no INTEGER NOT NULL CHECK(batch_no > 0),
    digest TEXT NOT NULL,
    last_sequence INTEGER CHECK(last_sequence >= 0),
    pending TEXT,
    PRIMARY KEY(stream, batch_no),
    CHECK((last_sequence IS NULL) = (pending IS NOT NULL))
);
CREATE INDEX uplink_gaps ON uplink_batches(stream, batch_no) WHERE last_sequence IS NULL;

CREATE TABLE practice_activity (
    practice TEXT PRIMARY KEY REFERENCES practices(id),
    last_at INTEGER NOT NULL CHECK(last_at > 0)
);

CREATE TABLE relay_cleanup (
    collection TEXT PRIMARY KEY,
    cursor TEXT NOT NULL,
    due INTEGER NOT NULL
);

CREATE TABLE downlink_v2 (
    practice TEXT PRIMARY KEY REFERENCES outbox(id),
    delivery_id TEXT NOT NULL UNIQUE,
    digest TEXT NOT NULL,
    published_at INTEGER
);

CREATE TABLE pc_recovery (
    id TEXT PRIMARY KEY,
    stream TEXT NOT NULL,
    through_seq INTEGER NOT NULL,
    digest TEXT NOT NULL,
    finished INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE pc_restore_guard (
    singleton INTEGER PRIMARY KEY CHECK(singleton = 1)
);
