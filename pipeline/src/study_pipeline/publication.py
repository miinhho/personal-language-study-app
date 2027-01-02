"""Guard the published dictionary and verify a deferred Windows replacement."""

import sqlite3
from contextlib import closing
from pathlib import Path

from .artifacts import dependencies, digest, read_manifest
from .neighbors import DEFAULT_K
from .packing import validate_layout
from .validation import is_compact


def existing_tables(path: Path) -> set[str]:
    if not path.exists():
        return set()
    with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
        if is_compact(db):
            validate_layout(db)
            # Callers operate on the same public columns in either layout.
            return {
                "senses",
                "forms",
                "relations",
                "provenance",
                "embeddings",
                "usage_hints",
                "build_manifest",
            }
        rows = db.execute(
            "SELECT type,name FROM sqlite_schema WHERE type != 'index' AND name NOT GLOB 'sqlite_*'"
        )
        tables = set()
        for kind, name in rows:
            if kind != "table":
                raise ValueError(f"Unexpected {kind} in {path}. Preserve it and check the path.")
            tables.add(name)
        return tables


def dictionary_target(path: Path):
    # Replacing the main file cannot safely replace a live SQLite journal.
    if any(Path(str(path) + suffix).exists() for suffix in ("-wal", "-shm", "-journal")):
        raise ValueError(f"SQLite sidecar at {path}. Close the database before rebuilding.")
    if not path.exists():
        return None
    stat = path.stat()
    tables = existing_tables(path)
    # The first editions predate usage hints and full embedding coverage.
    core = {"senses", "forms", "relations", "provenance"}
    if tables and not core <= tables <= core | {"embeddings", "usage_hints", "build_manifest"}:
        raise ValueError(f"Not a standalone dictionary: {path}. Preserve it and check the path.")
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
