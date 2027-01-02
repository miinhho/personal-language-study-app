-- +goose Up

-- The old queue is the only complete copy of ruby spans and original
-- base meanings. A missing or misidentified source must fail migration.
CREATE TABLE practice_documents (
    id TEXT PRIMARY KEY NOT NULL REFERENCES practices(id),
    payload TEXT NOT NULL CHECK(json_valid(payload) AND json_extract(payload,'$.id') IS id)
);
INSERT INTO practice_documents(id,payload)
SELECT p.id,o.payload FROM practices p LEFT JOIN outbox o ON o.id=p.id;
