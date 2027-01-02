PRAGMA user_version=3;
CREATE TABLE senses(
    id INTEGER PRIMARY KEY, public_id TEXT NOT NULL UNIQUE,
    lang TEXT NOT NULL CHECK(lang IN ('en','ja')),
    lemma TEXT NOT NULL CHECK(length(lemma)>0), gloss TEXT NOT NULL CHECK(length(gloss)>0),
    reading TEXT NOT NULL
);
CREATE INDEX by_lemma ON senses(lang,lemma);
CREATE TABLE relation_kinds(id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL);
-- Scaling by 2^24 is exact. SQLite stores whole results as integers and keeps
-- other values as REAL. Divide by 16777216.0 to recover the original score.
CREATE TABLE relations(
    source INTEGER NOT NULL REFERENCES senses(id),
    target INTEGER NOT NULL REFERENCES senses(id) CHECK(target<>source),
    kind INTEGER NOT NULL REFERENCES relation_kinds(id),
    score_scaled NUMERIC NOT NULL CHECK(score_scaled BETWEEN -16777216 AND 16777216),
    PRIMARY KEY(source,kind,target)
) WITHOUT ROWID;
CREATE TABLE provenance(name TEXT PRIMARY KEY, url TEXT NOT NULL, sha256 TEXT NOT NULL);
CREATE TABLE usage_hints(
    sense INTEGER PRIMARY KEY REFERENCES senses(id),
    part_of_speech TEXT NOT NULL, register_note TEXT NOT NULL, synset_example TEXT NOT NULL
);
CREATE TABLE forms(
    lemma TEXT NOT NULL, reading TEXT NOT NULL, sense INTEGER NOT NULL REFERENCES senses(id),
    ordinal INTEGER NOT NULL, PRIMARY KEY(lemma,reading,sense)
) WITHOUT ROWID;
CREATE TABLE embeddings(
    sense INTEGER PRIMARY KEY REFERENCES senses(id), vector BLOB NOT NULL CHECK(length(vector)=768)
);
CREATE TABLE build_manifest(name TEXT PRIMARY KEY, value TEXT NOT NULL) WITHOUT ROWID;
