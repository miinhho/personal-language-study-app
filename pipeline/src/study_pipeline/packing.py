"""Compact the staged dictionary without changing the read-only SQL interface."""

import sqlite3
from contextlib import closing
from importlib.resources import files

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
