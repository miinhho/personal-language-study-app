"""Stage, validate and publish the complete dictionary on the same filesystem."""

import gzip
import sqlite3
from contextlib import closing, contextmanager
from pathlib import Path
from shutil import rmtree
from tempfile import mkdtemp
from zipfile import ZipFile

import ijson

from .artifacts import (
    INPUTS,
    LANGUAGES,
    catalog_key,
    dependencies,
    digest,
    graph_key,
    read_manifest,
    seal,
)
from .conversation import RESOURCE, conversation
from .encoder import ENCODING, Encoder, cache_key, encode
from .english import english
from .japanese import japanese
from .lexicon import SCHEMA
from .neighbors import DEFAULT_K, edges
from .packing import BY_LEMMA, pack, update_aliases
from .publication import candidate_path, dictionary_target, existing_tables, publish_pending
from .sources import DATA, DICTIONARIES, EMBEDDER, inflection_resources, prepare, verify
from .validation import check_neighbors, check_sample, check_scores, validate

CACHE_ID = int.from_bytes(b"SVEC")


def require_files(files, reuse_only):
    if reuse_only:
        for name, (_, expected) in files.items():
            verify(DATA / name, expected)
    else:
        prepare(files)


def import_sources(db, lang):
    if lang == "en":
        with (
            gzip.open(DATA / "oewn.xml.gz") as stream,
            (DATA / "scowl-pre.txt").open(encoding="utf-8") as scowl,
        ):
            en = english(db, stream, scowl)
        db.executemany("INSERT INTO provenance VALUES(?,?,?)", inflection_resources())
        return en + conversation(db)
    with ZipFile(DATA / "jmdict.zip") as archive:
        name = "jmdict-eng-3.6.2.json"
        with archive.open(name) as stream:
            labels = next(ijson.items(stream, "tags"))
        with archive.open(name) as stream:
            return japanese(db, stream, labels)


def copy_language(db, lang):
    count = db.execute("INSERT INTO senses SELECT * FROM old.senses WHERE lang=?", (lang,)).rowcount
    for table in ("forms", "usage_hints"):
        db.execute(
            f"INSERT INTO {table} SELECT d.* FROM old.{table} d JOIN old.senses s ON s.id=d.sense WHERE s.lang=?",
            (lang,),
        )
    db.execute(
        """INSERT INTO relations SELECT r.* FROM old.relations r
        JOIN old.senses s ON s.id=r.source WHERE s.lang=? AND r.kind!='embedding'""",
        (lang,),
    )
    if lang == "en":
        db.execute(
            """INSERT INTO provenance SELECT * FROM old.provenance
            WHERE name LIKE 'lemminflect/%' OR name=?""",
            (RESOURCE,),
        )
    return count


def check_identity(db, previous, expected):
    counts = dict(db.execute("SELECT lang,count(*) FROM senses GROUP BY lang"))
    if counts != expected:
        raise ValueError(f"Incomplete dictionary: {counts}, expected {expected}")
    if previous:
        missing = db.execute("""SELECT p.id FROM old.senses p LEFT JOIN main.senses s ON s.id=p.id
                             WHERE s.id IS NULL OR (s.lang,s.lemma,s.reading,s.gloss) <>
                             (p.lang,p.lemma,p.reading,p.gloss) LIMIT 1""").fetchone()
        if missing:
            raise ValueError(f"Missing or changed existing sense: {missing[0]}")


def sense_inputs(db, lang, schema="main"):
    # Identical Japanese spellings and translations can mask different
    # readings or registers. Keep the stored spelling intact for deduplication.
    if lang == "ja":
        return db.execute(f"""
            WITH variants AS (
                SELECT id,lemma,gloss,reading,count(*) OVER (PARTITION BY lemma,gloss) AS n
                FROM {schema}.senses WHERE lang='ja'
            )
            SELECT id,lemma,CASE WHEN n>1 THEN
                trim(reading || ' ' || coalesce(register_note,'')) || ': ' || gloss
                ELSE gloss END
            FROM variants LEFT JOIN {schema}.usage_hints ON sense=id ORDER BY id
        """).fetchall()
    return db.execute(
        f"SELECT id,lemma,gloss FROM {schema}.senses WHERE lang=? ORDER BY id", (lang,)
    ).fetchall()


def previous_vectors(db, rows, state, destination):
    """A pre-manifest vector needs independent evidence of its exact encoder input."""
    keys = {sid: cache_key(f"{lemma}: {text}") for sid, lemma, text in rows}
    old = {}
    # Old vectors are stored on disk in insertion order. Sequential scan
    # avoids hundreds of thousands of random BLOB reads through by_lemma.
    for sid, vector in db.execute("SELECT sense,vector FROM old.embeddings"):
        if sid in keys:
            key = keys[sid]
            if old.setdefault(key, vector) != vector:
                raise ValueError(f"Conflicting stored vectors for the same input: {sid}")
    if state:
        return old
    cache = destination.parent / "encoder-cache.sqlite"
    if ENCODING != "query-v1" or existing_tables(cache) != {"vectors"}:
        return {}
    # Only matching pairs in two independent files are migration evidence.
    # Do not add columns or rows to an unidentified legacy cache.
    with closing(sqlite3.connect(cache.as_uri() + "?mode=ro", uri=True)) as legacy:
        return {
            k: v for k, v in legacy.execute("SELECT key,vector FROM vectors") if old.get(k) == v
        }


def copy_neighbors(db, lang):
    db.execute(
        """INSERT INTO relations SELECT r.* FROM old.relations r
        JOIN old.senses s ON s.id=r.source WHERE s.lang=? AND r.kind='embedding'""",
        (lang,),
    )


def add_language(db, cache, model, lang, destination, tables, state, manifest):
    rows = sense_inputs(db, lang)
    previous = {}
    old_rows = []
    if {"embeddings", "usage_hints"} <= tables:
        provenance = dict(db.execute("SELECT name,sha256 FROM old.provenance"))
        if all(provenance.get(name) == sha for name, (_, sha) in EMBEDDER.items()) and (
            not state or state["encoder"] == manifest["encoder"]
        ):
            old_rows = sense_inputs(db, lang, "old")
            if "storage" in state:
                # A rounded vector cannot become an encoder cache entry or seed a new graph.
                if rows == old_rows and state["search"] == manifest["search"]:
                    db.execute(
                        """INSERT INTO embeddings SELECT e.* FROM old.embeddings e
                        JOIN old.senses s ON s.id=e.sense WHERE s.lang=?""",
                        (lang,),
                    )
                    copy_neighbors(db, lang)
                    manifest[lang + ".graph"] = state[lang + ".graph"]
                    return
            else:
                previous = previous_vectors(db, old_rows, state, destination)
    vectors = encode(cache, model, rows, previous)
    db.executemany(
        "INSERT INTO embeddings VALUES(?,?)",
        ((row[0], v.astype("<f2").tobytes()) for row, v in zip(rows, vectors, strict=True)),
    )
    key = lang + ".graph"
    manifest[key] = graph_key(manifest["search"], rows, vectors)
    if state:
        reusable = state.get(key) == manifest[key]
    else:
        # Legacy dictionaries have no recorded FAISS parameters. Require
        # full input correspondence plus the known exact 20-neighbor contract.
        reusable = (
            DEFAULT_K == 20
            and rows == old_rows
            and all(cache_key(f"{lemma}: {text}") in previous for _, lemma, text in rows)
        )
    if reusable and not state:
        # Test legacy edges before copying. A failure invalidates only this
        # language's neighborhood, not its already verified input vectors.
        with closing(sqlite3.connect(destination.as_uri() + "?mode=ro", uri=True)) as old:
            try:
                check_neighbors(old, DEFAULT_K, only=lang)
                check_scores(old, lang, rows, vectors)
                check_sample(old, rows, vectors)
            except ValueError as error:
                if model is None:
                    raise
                print(lang, "rebuilding invalid neighbors:", error, flush=True)
                reusable = False
    if reusable:
        copy_neighbors(db, lang)
    else:
        if model is None:
            raise ValueError(f"{lang} requires a full neighbor search")
        db.executemany(
            "INSERT INTO relations VALUES(?,?,'embedding',?)", edges(rows, vectors, DEFAULT_K)
        )
    print(lang, len(rows), "senses, neighbors", "reused" if reusable else "computed", flush=True)
    if not reusable or state:
        check_sample(db, rows, vectors)


@contextmanager
def open_cache(path, reuse_only):
    if path.is_symlink():
        raise ValueError(f"Not a standalone encoder cache: {path}")
    tables = existing_tables(path)
    if path.exists():
        if tables and tables != {"vectors"}:
            raise ValueError(f"Not a standalone encoder cache: {path}")
        with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
            if db.execute("PRAGMA application_id").fetchone() != (CACHE_ID,):
                raise ValueError(f"Not a standalone encoder cache: {path}")
    if reuse_only:
        # A previous process can stop after marking ownership but before
        # the first batch creates vectors. Leave the empty cache untouched.
        target = path.as_uri() + "?mode=ro" if tables else ":memory:"
        with closing(sqlite3.connect(target, uri=True)) as db:
            yield db
    else:
        with closing(sqlite3.connect(path)) as db:
            db.execute(f"PRAGMA application_id={CACHE_ID}")
            yield db


def build_staged(staged, destination, state, manifest, refresh, tables, reuse_only):
    # Import changed sources first. A forms-only update can use the published
    # database as its base without rebuilding the other language or the graph.
    source = staged.with_name("imports.sqlite")
    with closing(sqlite3.connect(source.as_uri(), uri=True)) as db:
        db.execute("PRAGMA cache_size=-131072")
        db.executescript(SCHEMA)
        if tables:
            db.execute("ATTACH DATABASE ? AS old", (destination.as_uri() + "?mode=ro",))
        with db:
            db.executemany(
                "INSERT INTO provenance VALUES(?,?,?)",
                [(k, *v) for k, v in (DICTIONARIES | EMBEDDER).items()],
            )
            expected = {}
            for lang in LANGUAGES:
                if lang in refresh:
                    require_files({k: DICTIONARIES[k] for k in INPUTS[lang]}, reuse_only)
                    expected[lang] = import_sources(db, lang)
                    manifest[lang + ".catalog"] = catalog_key(db, lang)
            db.execute(BY_LEMMA)
        if refresh and all(
            state.get(k) == v for k, v in manifest.items() if k not in {*refresh, "destination"}
        ):
            check_identity(db, None, expected)
            for lang in LANGUAGES:
                manifest[lang + ".graph"] = state[lang + ".graph"]
                manifest[lang + ".catalog"] = state[lang + ".catalog"]
            update_aliases(destination, source, staged)
            print("Updated forms only:", sorted(refresh), flush=True)
        else:
            with db:
                for lang in LANGUAGES:
                    if lang not in refresh:
                        expected[lang] = copy_language(db, lang)
                        manifest[lang + ".catalog"] = catalog_key(db, lang)
            check_identity(db, tables, expected)
            cache_path = destination.parent / "encoder-cache-v2.sqlite"
            model = None if reuse_only else Encoder(fetch=True)
            with open_cache(cache_path, reuse_only) as cache:
                for lang in LANGUAGES:
                    with db:
                        add_language(db, cache, model, lang, destination, tables, state, manifest)
            pack(db)
    if not staged.exists():
        source.replace(staged)
    with closing(sqlite3.connect(staged)) as db:
        validate(db, DEFAULT_K)
        with db:
            seal(db, manifest)


def rebuild(destination: Path, *, language=None, reuse_only=False, publish=None, stage=None):
    if language is not None and language not in LANGUAGES:
        raise ValueError("Expected en or ja")
    if destination.is_symlink():
        raise ValueError("Choose a dictionary file, not a symbolic link")
    destination = destination.resolve()
    destination.parent.mkdir(exist_ok=True)
    if stage is not None:
        if (
            publish is not None
            or stage.absolute() != candidate_path(destination)
            or stage.is_symlink()
        ):
            raise ValueError("Expected a new sibling .next.sqlite candidate")
        if stage.exists() or dictionary_target(stage):
            raise ValueError("Candidate already exists")
    lock = destination.with_name(destination.name + ".building")
    try:
        lock.mkdir()
    except FileExistsError as exc:
        raise ValueError(f"Another build may be running. Check {lock}") from exc
    try:
        if publish is not None:
            publish_pending(publish.absolute(), destination)
        else:
            refresh_dictionary(destination, language, reuse_only, stage)
    finally:
        lock.rmdir()


def refresh_dictionary(destination, language, reuse_only, stage):
    original = dictionary_target(destination)
    tables = existing_tables(destination)
    state = {}
    if tables and "build_manifest" not in tables:
        with closing(sqlite3.connect(destination.as_uri() + "?mode=ro", uri=True)) as db:
            sources = {name for (name,) in db.execute("SELECT name FROM provenance")}
            if not {"jmdict.zip", "oewn.xml.gz"} <= sources:
                raise ValueError(f"Not a standalone dictionary: {destination}")
    if "build_manifest" in tables:
        with closing(sqlite3.connect(destination.as_uri() + "?mode=ro", uri=True)) as db:
            state = read_manifest(db)
    manifest = dependencies(DEFAULT_K)
    stale = {key for key, value in manifest.items() if state.get(key) != value}
    if language and stale - {language}:
        raise ValueError(
            "Other inputs changed or no complete build exists. Refresh both languages."
        )
    if reuse_only and not tables:
        raise ValueError("No published dictionary to reuse")
    if not stale and not language:
        print("Dictionary already current:", destination)
        return
    refresh = set(LANGUAGES) if "schema" in stale else stale.intersection(LANGUAGES)
    if language:
        refresh.add(language)
    manifest["destination"] = digest(original)
    folder = Path(mkdtemp(prefix=f"{destination.stem}-pending-", dir=destination.parent))
    staged = folder / "next.sqlite"
    retain = False
    try:
        build_staged(staged, destination, state, manifest, refresh, tables, reuse_only)
        # Encoding can take hours. Do not overwrite a new or modified database.
        if not dependencies(DEFAULT_K).items() <= manifest.items():
            raise ValueError("Build inputs changed during processing")
        if dictionary_target(destination) != original:
            raise ValueError(f"Dictionary changed during build: {destination}")
        if stage is not None:
            # Linking on the same filesystem fails atomically if a file already exists.
            stage.hardlink_to(staged)
            return
        try:
            staged.replace(destination)
        except PermissionError as exc:
            # The stage has passed validation and its connection is closed.
            # Recheck the target and inputs before a later --publish.
            retain = True
            raise PermissionError(
                f"Could not replace {destination}. Stop the service using it, "
                f'then rerun with --publish "{staged}".'
            ) from exc
    finally:
        if not retain:
            rmtree(folder)
