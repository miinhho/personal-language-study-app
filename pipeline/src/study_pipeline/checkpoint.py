"""Resumable inference for a single publication destination."""

import sqlite3
from contextlib import closing, contextmanager
from hashlib import file_digest, sha256
from itertools import batched

from .encoder import BATCH, encoder_id
from .publication import dictionary_target


def checkpoint_path(destination):
    return destination.with_name(destination.name + ".encoding.sqlite")


def fingerprint(path):
    with path.open("rb") as stream:
        return file_digest(stream, "sha256").hexdigest()


def discard_checkpoint(destination, expected):
    """Only the exact checkpoint sealed into this publication is disposable."""
    path = checkpoint_path(destination)
    if not expected or not path.exists() or path.is_symlink():
        return
    original = dictionary_target(path)
    if fingerprint(path) != expected:
        return
    with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
        verify_cache(db, path)
    if dictionary_target(path) != original:
        raise ValueError("Checkpoint changed during cleanup")
    path.unlink()


def cache_key(text: str):
    return sha256((encoder_id() + text).encode()).hexdigest()


def checksum(key, vector):
    return sha256(key.encode() + vector).digest()


CACHE_ID = int.from_bytes(b"SV16")


def verify_cache(db, path):
    objects = set(db.execute("SELECT type,name FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'"))
    if db.execute("PRAGMA application_id").fetchone() != (CACHE_ID,) or objects - {
        ("table", "vectors")
    }:
        raise ValueError(f"Not a standalone encoder cache: {path}")


@contextmanager
def open_cache(path):
    if path.is_symlink():
        raise ValueError(f"Not a standalone encoder cache: {path}")
    new = not path.exists()
    with closing(sqlite3.connect(path)) as db:
        if new:
            db.execute(f"PRAGMA application_id={CACHE_ID}")
        else:
            verify_cache(db, path)
        yield db


def encode(cache, model, rows):
    """Commit only new inputs. Keep the exact bytes used in the publication."""
    cache.execute("""CREATE TABLE IF NOT EXISTS vectors(
        key TEXT PRIMARY KEY, vector BLOB NOT NULL, checksum BLOB NOT NULL)""")
    vectors = [None] * len(rows)
    # Sort by length to limit padding. Each committed block survives an interrupted build.
    order = sorted(range(len(rows)), key=lambda i: len(rows[i][2]))
    for block in batched(order, 512):
        texts = [f"{rows[i][1]}: {rows[i][2]}" for i in block]
        keys = [cache_key(t) for t in texts]
        found = {}
        params = ",".join("?" for _ in keys)
        for key, blob, saved in cache.execute(
            f"SELECT key,vector,checksum FROM vectors WHERE key IN ({params})", keys
        ):
            if isinstance(blob, bytes) and len(blob) == 768 and checksum(key, blob) == saved:
                found[key] = blob
        missing = {key: text for key, text in zip(keys, texts, strict=True) if key not in found}
        for batch in batched(missing, BATCH):
            encoded = model.embed([missing[key] for key in batch])
            for key, v in zip(batch, encoded, strict=True):
                found[key] = v.astype("<f2").tobytes()
        for i, key in zip(block, keys, strict=True):
            vectors[i] = found[key]
        if missing:
            with cache:
                cache.executemany(
                    "INSERT OR REPLACE INTO vectors VALUES(?,?,?)",
                    ((key, found[key], checksum(key, found[key])) for key in missing),
                )
    return vectors
