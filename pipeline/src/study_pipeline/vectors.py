"""Resolve encoder inputs against the last verified dictionary before inference."""

import sqlite3
from contextlib import closing

from .artifacts import LANGUAGES, graph_key
from .checkpoint import checkpoint_path, encode, fingerprint, open_cache
from .encoder import Encoder


def sense_inputs(db, lang):
    # Identical Japanese spellings and translations can mask different
    # readings or registers. Keep the stored spelling intact for deduplication.
    if lang == "ja":
        return db.execute("""
            WITH variants AS (
                SELECT id,public_id,lemma,gloss,reading,count(*) OVER (PARTITION BY lemma,gloss) AS n
                FROM senses WHERE lang='ja'
            )
            SELECT public_id,lemma,CASE WHEN n>1 THEN
                trim(reading || ' ' || coalesce(register_note,'')) || ': ' || gloss
                ELSE gloss END
            FROM variants LEFT JOIN usage_hints ON sense=id ORDER BY public_id
        """).fetchall()
    return db.execute(
        "SELECT public_id,lemma,gloss FROM senses WHERE lang=? ORDER BY public_id", (lang,)
    ).fetchall()


def published_vectors(destination, state, manifest, lang, rows):
    """Match pre-refresh model inputs, including Japanese reading and register changes."""
    blobs = [None] * len(rows)
    if state.get("encoder") != manifest["encoder"]:
        return blobs
    wanted = {}
    for i, (_, lemma, text) in enumerate(rows):
        wanted.setdefault((lemma, text), []).append(i)
    with closing(sqlite3.connect(destination.as_uri() + "?mode=ro", uri=True)) as old:
        for source in (lang, *[other for other in LANGUAGES if other != lang]):
            inputs = sense_inputs(old, source)
            if graph_key(state, inputs) != state[source + ".graph"]:
                continue
            vectors = old.execute(
                """
                SELECT e.vector FROM senses s JOIN embeddings e ON e.sense=s.id
                WHERE s.lang=? ORDER BY s.public_id""",
                (source,),
            )
            for (sid, lemma, text), (blob,) in zip(inputs, vectors, strict=True):
                for i in wanted.get((lemma, text), ()):
                    if blobs[i] is None or rows[i][0] == sid:
                        blobs[i] = blob
            if None not in blobs:
                break
    return blobs


def resolve_vectors(destination, state, manifest, lang, rows):
    blobs = published_vectors(destination, state, manifest, lang, rows)
    missing = [i for i, blob in enumerate(blobs) if blob is None]
    if missing:
        path = checkpoint_path(destination)
        with open_cache(path) as cache:
            fresh = encode(cache, Encoder(fetch=True), [rows[i] for i in missing])
        for i, blob in zip(missing, fresh, strict=True):
            blobs[i] = blob
        manifest["checkpoint"] = fingerprint(path)
    print(
        lang, "published vectors reused:", len(rows) - len(missing), "pending inputs:", len(missing)
    )
    return blobs
