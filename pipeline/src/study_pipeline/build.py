"""Build the read-only lexicon in a private candidate before publication."""

import gzip
import sqlite3
from contextlib import closing
from pathlib import Path
from shutil import copyfile, rmtree
from tempfile import mkdtemp
from zipfile import ZipFile

import ijson

from .artifacts import (
    INPUTS,
    LANGUAGES,
    REFRESH_SQL,
    dependencies,
    digest,
    graph_key,
    read_manifest,
    seal,
)
from .checkpoint import checkpoint_path, discard_checkpoint
from .conversation import conversation
from .english import english
from .japanese import japanese
from .lexicon import SCHEMA, SCORE_SCALE
from .neighbors import DEFAULT_K, edges
from .publication import candidate_path, check_schema, dictionary_target, publish_pending
from .sources import DATA, DICTIONARIES, EMBEDDER, inflection_resources, prepare, verify
from .validation import check_hints, check_sample, stored_matrix, validate
from .vectors import resolve_vectors, sense_inputs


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


def import_languages(db, languages, reuse_only):
    db.executescript(SCHEMA)
    db.execute("PRAGMA cache_size=-131072")
    db.execute("PRAGMA foreign_keys=ON")
    with db:
        db.executemany(
            "INSERT INTO provenance VALUES(?,?,?)",
            [(k, *v) for k, v in DICTIONARIES.items()],
        )
        for lang in languages:
            require_files({k: DICTIONARIES[k] for k in INPUTS[lang]}, reuse_only)
            expected = import_sources(db, lang)
            if not expected or db.execute(
                "SELECT count(*) FROM senses WHERE lang=?", (lang,)
            ).fetchone() != (expected,):
                raise ValueError(f"Incomplete {lang} dictionary")
        check_hints(db)


def refresh_sources(db, source, languages):
    """Resolve the incoming publication's local keys once, through the public IDs."""
    db.execute("ATTACH DATABASE ? AS fresh", (source.as_uri() + "?mode=ro",))
    with db:
        for lang in languages:
            missing = db.execute(
                """SELECT s.public_id FROM main.senses s LEFT JOIN fresh.senses n
                ON s.public_id=n.public_id WHERE s.lang=? AND (n.id IS NULL OR
                (s.lang,s.lemma,s.gloss,s.reading)<>(n.lang,n.lemma,n.gloss,n.reading)) LIMIT 1""",
                (lang,),
            ).fetchone()
            if missing:
                raise ValueError(f"Missing or changed existing sense: {missing[0]}")
        db.executescript(REFRESH_SQL)
        if "en" in languages:
            db.execute("DELETE FROM main.provenance")
        db.execute("INSERT OR REPLACE INTO main.provenance SELECT * FROM fresh.provenance")
    db.execute("DETACH DATABASE fresh")


def update_graph(db, lang, destination, state, manifest, reuse_only) -> bool:
    rows = sense_inputs(db, lang)
    key = lang + ".graph"
    manifest[key] = graph_key(manifest, rows)
    if manifest[key] == state.get(key):
        return False
    if reuse_only:
        raise ValueError(f"{lang} requires a full neighbor search")
    blobs = resolve_vectors(destination, state, manifest, lang, rows)
    vectors = stored_matrix(blobs)
    ids = dict(db.execute("SELECT public_id,id FROM senses WHERE lang=?", (lang,)))
    local = [(ids[sid], lemma, text) for sid, lemma, text in rows]
    with db:
        db.execute("INSERT OR IGNORE INTO relation_kinds(name) VALUES('embedding')")
        kind = db.execute("SELECT id FROM relation_kinds WHERE name='embedding'").fetchone()[0]
        db.execute(
            """DELETE FROM relations WHERE kind=? AND source IN
            (SELECT id FROM senses WHERE lang=?)""",
            (kind, lang),
        )
        db.executemany(
            "INSERT OR REPLACE INTO embeddings VALUES(?,?)",
            ((row[0], blob) for row, blob in zip(local, blobs, strict=True)),
        )
        db.executemany(
            "INSERT INTO relations VALUES(?,?,?,?)",
            (
                (src, dst, kind, score * SCORE_SCALE)
                for src, dst, score in edges(local, vectors, DEFAULT_K)
            ),
        )
        check_sample(db, local, vectors)
    return True


def build_staged(staged, destination, state, manifest, refresh, reuse_only):
    if state:
        copyfile(destination, staged)
    with closing(sqlite3.connect(staged.as_uri(), uri=True)) as db:
        if state:
            db.execute("PRAGMA cache_size=-131072")
        if not state:
            import_languages(db, LANGUAGES, reuse_only)
        elif refresh:
            source = staged.with_name("imports.sqlite")
            with closing(sqlite3.connect(source)) as incoming:
                import_languages(incoming, sorted(refresh), reuse_only)
            refresh_sources(db, source, refresh)
        rebuilt = False
        for lang in LANGUAGES:
            if update_graph(db, lang, destination, state, manifest, reuse_only):
                rebuilt = True
        if rebuilt:
            # Replacing a language's edges leaves gaps inside occupied B-tree pages.
            db.execute("VACUUM")
        validate(db, DEFAULT_K)
        with db:
            db.executemany(
                "INSERT OR REPLACE INTO provenance VALUES(?,?,?)",
                [(k, *v) for k, v in EMBEDDER.items()],
            )
            seal(db, manifest)


def rebuild(
    destination: Path,
    *,
    language=None,
    reuse_only=False,
    publish=None,
    stage=None,
    defer_cleanup=False,
    finish=False,
):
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
        if dictionary_target(stage) is not None:
            raise ValueError("Candidate already exists")
    lock = destination.with_name(destination.name + ".building")
    try:
        lock.mkdir()
    except FileExistsError as exc:
        raise ValueError(f"Another build may be running. Check {lock}") from exc
    try:
        if finish:
            if not checkpoint_path(destination).exists():
                return
            with closing(sqlite3.connect(destination.as_uri() + "?mode=ro", uri=True)) as db:
                check_schema(db)
                state = read_manifest(db)
        elif publish is not None:
            state = publish_pending(publish.absolute(), destination)
        else:
            state = refresh_dictionary(destination, language, reuse_only, stage)
        if state and not defer_cleanup:
            discard_checkpoint(destination, state.get("checkpoint"))
    finally:
        lock.rmdir()


def refresh_dictionary(destination, language, reuse_only, stage):
    original = dictionary_target(destination)
    state = {}
    if original:
        with closing(sqlite3.connect(destination.as_uri() + "?mode=ro", uri=True)) as db:
            check_schema(db)
            state = read_manifest(db)
    manifest = dependencies(DEFAULT_K)
    stale = {key for key, value in manifest.items() if state.get(key) != value}
    if language and stale - {language}:
        raise ValueError(
            "Other inputs changed or no complete build exists. Refresh both languages."
        )
    if reuse_only and not state:
        raise ValueError("No published dictionary to reuse")
    if not stale and not language:
        print("Dictionary already current:", destination)
        # A Windows installer may still be checking the new service before commit.
        return
    refresh = set(LANGUAGES) if "schema" in stale else stale.intersection(LANGUAGES)
    if language:
        refresh.add(language)
    manifest["destination"] = digest(original)
    folder = Path(mkdtemp(prefix=f"{destination.stem}-pending-", dir=destination.parent))
    staged = folder / "next.sqlite"
    retain = False
    try:
        build_staged(staged, destination, state, manifest, refresh, reuse_only)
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
            return manifest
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
