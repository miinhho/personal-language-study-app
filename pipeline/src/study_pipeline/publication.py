"""Guard the published dictionary and verify a deferred Windows replacement."""

import sqlite3
from contextlib import closing
from pathlib import Path

from .artifacts import dependencies, digest, read_manifest
from .lexicon import SCHEMA
from .neighbors import DEFAULT_K


def check_schema(db):
    sql = """SELECT type,name,sql FROM sqlite_schema
        WHERE name NOT GLOB 'sqlite_*' ORDER BY type,name"""
    with closing(sqlite3.connect(":memory:")) as expected:
        expected.executescript(SCHEMA)
        if (
            db.execute(sql).fetchall() != expected.execute(sql).fetchall()
            or db.execute("PRAGMA user_version").fetchone()
            != expected.execute("PRAGMA user_version").fetchone()
        ):
            raise ValueError("Not a standalone current dictionary. Keep the original file.")


def dictionary_target(path: Path):
    # Replacing the main file cannot safely replace a live SQLite journal.
    if any(Path(str(path) + suffix).exists() for suffix in ("-wal", "-shm", "-journal")):
        raise ValueError(f"SQLite sidecar at {path}. Close the database before rebuilding.")
    if not path.exists():
        return None
    stat = path.stat()
    return stat.st_dev, stat.st_ino, stat.st_size, stat.st_mtime_ns


def candidate_path(destination):
    return destination.with_suffix(".next.sqlite")


def publish_pending(staged, destination):
    # An operator may have installed a newer dictionary while this file
    # waited for a Windows reader to close. Never replace that new file.
    if staged != candidate_path(destination) and (
        staged.name != "next.sqlite"
        or staged.parent.parent != destination.parent
        or not staged.parent.name.startswith(f"{destination.stem}-pending-")
    ):
        raise ValueError("Expected a pending dictionary next to the publication")
    if staged.is_symlink():
        raise ValueError("Expected a regular candidate file")
    original = dictionary_target(destination)
    candidate = dictionary_target(staged)
    if not candidate:
        raise ValueError("Missing pending dictionary")
    with closing(sqlite3.connect(staged.as_uri() + "?mode=ro", uri=True)) as db:
        check_schema(db)
        state = read_manifest(db)
        if db.execute("PRAGMA integrity_check").fetchone() != ("ok",):
            raise ValueError("Corrupt candidate")
    if state.get("destination") != digest(original):
        raise ValueError("Dictionary changed since this candidate was built")
    if not dependencies(DEFAULT_K).items() <= state.items():
        raise ValueError("Build inputs changed since this candidate was built")
    if dictionary_target(destination) != original or dictionary_target(staged) != candidate:
        raise ValueError("Dictionary changed during verification")
    staged.replace(destination)
    return state
