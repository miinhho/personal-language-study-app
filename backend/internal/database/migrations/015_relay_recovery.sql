-- +goose Up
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
