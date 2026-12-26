"""Shared dictionary schema, normalization and stable pinned-edition identifiers."""

from hashlib import sha256
from unicodedata import normalize

SCHEMA = """
CREATE TABLE senses(
    id TEXT PRIMARY KEY, lang TEXT NOT NULL CHECK(lang IN ('en','ja')),
    lemma TEXT NOT NULL CHECK(length(lemma)>0), gloss TEXT NOT NULL CHECK(length(gloss)>0),
    reading TEXT NOT NULL
);
CREATE TABLE relations(
    source TEXT NOT NULL REFERENCES senses(id),
    target TEXT NOT NULL REFERENCES senses(id) CHECK(target<>source),
    kind TEXT NOT NULL, score REAL NOT NULL CHECK(score BETWEEN -1 AND 1),
    PRIMARY KEY(source,kind,target)
) WITHOUT ROWID;
CREATE TABLE provenance(name TEXT PRIMARY KEY, url TEXT NOT NULL, sha256 TEXT NOT NULL);
CREATE TABLE usage_hints(
    sense TEXT PRIMARY KEY REFERENCES senses(id),
    part_of_speech TEXT NOT NULL, register_note TEXT NOT NULL, synset_example TEXT NOT NULL
) WITHOUT ROWID;
CREATE TABLE forms(
    lemma TEXT NOT NULL, reading TEXT NOT NULL, sense TEXT NOT NULL REFERENCES senses(id),
    ordinal INTEGER NOT NULL, PRIMARY KEY(lemma,reading,sense)
) WITHOUT ROWID;
"""
EDGE = "INSERT OR IGNORE INTO relations VALUES(?,?,?,1.0)"


def clean(value: str) -> str:
    return normalize("NFC", " ".join(value.split()))


def key(lang: str, source: str) -> str:
    return lang + "-" + sha256(source.encode()).hexdigest()[:24]


# Zero denotes an ordinary search alias, negative values derived forms.
# Positive ordinals identify authored JMdict spellings.
ALIAS = "INSERT OR IGNORE INTO forms VALUES(?, '', ?, 0)"
DERIVED_ALIAS = "INSERT OR IGNORE INTO forms VALUES(?, '', ?, -1)"
