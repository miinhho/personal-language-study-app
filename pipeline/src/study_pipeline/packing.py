"""Compact the staged dictionary without changing the read-only SQL interface."""

import sqlite3
from contextlib import closing
from importlib.resources import files
from shutil import copyfile

from .lexicon import SCHEMA

STORAGE_VERSION = 2
BY_LEMMA = "CREATE INDEX by_lemma ON senses(lang,lemma)"
PACK_SQL = files(__package__).joinpath("packing.sql").read_text(encoding="utf-8")
PHYSICAL_TABLES = (
    "senses",
    "sense_keys",
    "aliases",
    "usage_hints",
    "provenance",
    "relation_kinds",
    "edges",
    "embeddings",
)


def pack(db):
    """Replace staging tables in a completed, unpublished dictionary."""
    if db.in_transaction:
        raise ValueError("Commit staged data before packing")
    with db:
        db.executescript("BEGIN;\n" + PACK_SQL)
        db.execute(f"PRAGMA user_version={STORAGE_VERSION}")
    db.execute("VACUUM")


def _definitions(db):
    return db.execute("""
        SELECT type,name,sql FROM main.sqlite_schema
        WHERE name NOT GLOB 'sqlite_*' ORDER BY type,name
    """).fetchall()


def validate_layout(db):
    """Accept only the published tables, indexes and read-only views."""
    if db.execute("PRAGMA user_version").fetchone() != (STORAGE_VERSION,):
        raise ValueError("Unexpected dictionary storage version")
    with closing(sqlite3.connect(":memory:")) as empty:
        empty.executescript(SCHEMA)
        empty.execute(BY_LEMMA)
        empty.executescript(PACK_SQL)
        if _definitions(db) != _definitions(empty):
            raise ValueError("Unexpected dictionary layout")


def update_aliases(destination, source, staged):
    """Apply only changed spelling rows to a private copy of the immutable publication."""
    copyfile(destination, staged)
    with closing(sqlite3.connect(staged.as_uri(), uri=True)) as db, db:
        db.execute("ATTACH DATABASE ? AS fresh", (source.as_uri() + "?mode=ro",))
        db.execute("DELETE FROM build_manifest")
        # The importer records provenance for all pinned inputs, plus the English
        # auxiliary resources only when it actually imports English.
        if db.execute("SELECT 1 FROM fresh.senses WHERE lang='en' LIMIT 1").fetchone():
            db.execute("DELETE FROM main.provenance")
        db.execute("INSERT OR REPLACE INTO main.provenance SELECT * FROM fresh.provenance")
        db.execute("""DELETE FROM aliases AS a WHERE sense IN (
            SELECT k.key FROM fresh.senses s JOIN sense_keys k ON k.id=s.id
        ) AND NOT EXISTS (
            SELECT 1 FROM fresh.forms f JOIN sense_keys k ON k.id=f.sense
            WHERE f.lemma=a.lemma AND f.reading=a.reading AND k.key=a.sense
        )""")
        db.execute("""INSERT INTO aliases
            SELECT f.lemma,f.reading,k.key,f.ordinal
            FROM fresh.forms f LEFT JOIN sense_keys k ON k.id=f.sense WHERE true
            ON CONFLICT(lemma,reading,sense) DO UPDATE SET ordinal=excluded.ordinal
            WHERE aliases.ordinal<>excluded.ordinal""")
