"""Stage, validate and publish the complete dictionary on the same filesystem."""

import gzip
import sqlite3
from contextlib import closing
from pathlib import Path
from shutil import rmtree
from tempfile import mkdtemp
from time import perf_counter
from zipfile import ZipFile

import ijson

from .encoder import Encoder, encode
from .english import english
from .japanese import japanese
from .lexicon import SCHEMA
from .neighbors import DEFAULT_K, edges
from .sources import DATA, DICTIONARIES, EMBEDDER, inflection_resources, prepare
from .validation import check_sample, validate


def import_sources(db):
    from .conversation import conversation

    with (
        gzip.open(DATA / "oewn.xml.gz") as stream,
        (DATA / "scowl-pre.txt").open(encoding="utf-8") as scowl,
    ):
        en = english(db, stream, scowl)
    db.executemany("INSERT INTO provenance VALUES(?,?,?)", inflection_resources())
    en += conversation(db)
    with ZipFile(DATA / "jmdict.zip") as archive:
        name = "jmdict-eng-3.6.2.json"
        with archive.open(name) as stream:
            labels = next(ijson.items(stream, "tags"))
        with archive.open(name) as stream:
            ja = japanese(db, stream, labels)
    return {"en": en, "ja": ja}


def existing_tables(path: Path) -> set[str]:
    if not path.exists():
        return set()
    with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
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
    if tables and not core <= tables <= core | {"embeddings", "usage_hints"}:
        raise ValueError(f"Not a standalone dictionary: {path}. Preserve it and check the path.")
    return stat.st_dev, stat.st_ino, stat.st_size, stat.st_mtime_ns


def check_identity(db, destination: Path, expected):
    counts = dict(db.execute("SELECT lang,count(*) FROM senses GROUP BY lang"))
    if counts != expected:
        raise ValueError(f"Incomplete dictionary: {counts}, expected {expected}")
    if existing_tables(destination):
        db.execute("ATTACH DATABASE ? AS old", (destination.resolve().as_uri() + "?mode=ro",))
        missing = db.execute("""SELECT p.id FROM old.senses p LEFT JOIN main.senses s ON s.id=p.id
                             WHERE s.id IS NULL OR (s.lang,s.lemma,s.reading,s.gloss) <>
                             (p.lang,p.lemma,p.reading,p.gloss) LIMIT 1""").fetchone()
        db.execute("DETACH DATABASE old")
        if missing:
            raise ValueError(f"Missing or changed existing sense: {missing[0]}")


def sense_inputs(db, lang):
    # Identical Japanese spellings and translations can mask different
    # readings or registers. Keep the stored spelling intact for deduplication.
    if lang == "ja":
        return db.execute("""
            WITH variants AS (
                SELECT id,lemma,gloss,reading,count(*) OVER (PARTITION BY lemma,gloss) AS n
                FROM senses WHERE lang='ja'
            )
            SELECT id,lemma,CASE WHEN n>1 THEN
                trim(reading || ' ' || coalesce(register_note,'')) || ': ' || gloss
                ELSE gloss END
            FROM variants LEFT JOIN usage_hints ON sense=id ORDER BY id
        """).fetchall()
    return db.execute(
        "SELECT id,lemma,gloss FROM senses WHERE lang=? ORDER BY id", (lang,)
    ).fetchall()


def add_language(db, cache, model, lang):
    rows = sense_inputs(db, lang)
    start = perf_counter()
    vectors = encode(cache, model, rows)
    print(lang, len(rows), "vectors in seconds", round(perf_counter() - start, 2), flush=True)
    db.executemany(
        "INSERT INTO embeddings VALUES(?,?)",
        ((row[0], v.tobytes()) for row, v in zip(rows, vectors, strict=True)),
    )
    start = perf_counter()
    n = db.executemany(
        "INSERT INTO relations VALUES(?,?,'embedding',?)", edges(rows, vectors, DEFAULT_K)
    ).rowcount
    print(lang, n, "edges in seconds", round(perf_counter() - start, 2), flush=True)
    check_sample(db, rows, vectors)


def build_staged(staged, destination, files):
    with closing(sqlite3.connect(staged.as_uri(), uri=True)) as db:
        db.execute("PRAGMA cache_size=-131072")
        db.executescript(SCHEMA)
        with db:
            db.execute("""CREATE TABLE embeddings(
               sense TEXT PRIMARY KEY REFERENCES senses(id),vector BLOB NOT NULL)""")
            db.executemany(
                "INSERT INTO provenance VALUES(?,?,?)", [(k, *v) for k, v in files.items()]
            )
            expected = import_sources(db)
            db.execute("CREATE INDEX by_lemma ON senses(lang,lemma)")
        check_identity(db, destination, expected)
        model = Encoder()
        cache_path = destination.parent / "encoder-cache.sqlite"
        if existing_tables(cache_path) - {"vectors"}:
            raise ValueError(f"Not a standalone encoder cache: {cache_path}")
        with closing(sqlite3.connect(cache_path)) as cache:
            for lang in expected:
                with db:
                    add_language(db, cache, model, lang)
        db.execute("CREATE INDEX by_similarity ON relations(source,score DESC)")
        validate(db, DEFAULT_K)


def rebuild(destination: Path):
    destination = destination.resolve()
    original = dictionary_target(destination)
    files = DICTIONARIES | EMBEDDER
    prepare(files)
    folder = Path(mkdtemp(prefix=f"{destination.stem}-pending-", dir=destination.parent))
    staged = folder / "next.sqlite"
    retain = False
    try:
        build_staged(staged, destination, files)
        # Encoding can take hours. Do not overwrite a new or modified database.
        if dictionary_target(destination) != original:
            raise ValueError(f"Dictionary changed during build: {destination}")
        try:
            staged.replace(destination)
        except PermissionError as exc:
            # The stage has passed validation and its connection is closed.
            # Keep it in its unique directory for a manual replacement.
            retain = True
            raise PermissionError(
                f"Could not replace {destination}. Stop the service using it, then replace "
                f"the dictionary with the validated file at {staged}."
            ) from exc
    finally:
        if not retain:
            rmtree(folder)
