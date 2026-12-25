"""Check local real-data ingestion, semantic contrasts and retrieval accuracy."""

import sqlite3
from contextlib import closing
from time import perf_counter

import faiss
import numpy as np

from sources import DATA

# Each probe asks which of two senses of the same spelling fits a given context.
# A spelling-only index ties each pair by construction.
PROBES = [
    ("platform", "railway", "computer", "railway station"),
    ("platform", "computer", "railway", "computing system"),
    ("bank", "deposits", "sloping land", "money"),
    ("bank", "sloping land", "deposits", "river"),
    ("起きる", "wake up", "occur", "寝る"),
    ("向かう", "head towards", "confront", "歩く"),
]


def check_neighbors(db):
    # Every source in a language has the same number of other spellings
    # available, even when k exceeds the vocabulary size.
    for lang, smallest, largest, most_edges in db.execute("""
        SELECT lang,min(spellings),max(spellings),max(edges)
        FROM (
            SELECT s.lang, count(DISTINCT t.lemma) AS spellings, count(r.target) AS edges
            FROM embeddings e JOIN senses s ON s.id=e.sense
            LEFT JOIN relations r ON r.source=s.id AND r.kind='embedding'
            LEFT JOIN senses t ON t.id=r.target
            GROUP BY e.sense
        ) GROUP BY lang
    """):
        if smallest != largest or largest != most_edges:
            raise ValueError(f"Incomplete or duplicate {lang} neighbors")


def check(db):
    if (
        db.execute("PRAGMA integrity_check").fetchone() != ("ok",)
        or db.execute("PRAGMA foreign_key_check").fetchone()
    ):
        raise ValueError("Corrupt graph")
    if db.execute("""SELECT 1 FROM relations r JOIN senses s ON r.source=s.id
        JOIN senses t ON r.target=t.id WHERE s.lang<>t.lang OR (kind='embedding' AND s.lemma=t.lemma) LIMIT 1""").fetchone():
        raise ValueError("Invalid relation")
    check_neighbors(db)

    hits = dense_hits = 0
    for term, positive, negative, context in PROBES:
        lang = "en" if term.isascii() else "ja"
        values = []
        dense = []
        contexts = vectors_for(db, lang, context, "")
        for text in (positive, negative):
            senses = vectors_for(db, lang, term, text)
            dense.append((senses @ contexts.T).max())
            score = db.execute(
                """SELECT max(r.score) FROM senses s JOIN relations r ON s.id=r.source
                JOIN senses t ON r.target=t.id WHERE s.lang=? AND s.lemma=? AND instr(s.gloss,?)>0
                AND r.kind='embedding' AND t.lemma=?""",
                (lang, term, text, context),
            ).fetchone()[0]
            values.append(score if score is not None else -1.0)
        if dense[0] > dense[1]:
            dense_hits += 1
        if values[0] > values[1]:
            hits += 1
        else:
            print("Top-k miss", term, context)
    print("Top-k contrast hits", hits, "of", len(PROBES))
    print("Raw cosine contrast hits", dense_hits, "of", len(PROBES))

    for lang in ("en", "ja"):
        rows = db.execute(
            """SELECT vector FROM embeddings JOIN senses ON sense=id
            WHERE lang=? ORDER BY id LIMIT 4096""",
            (lang,),
        ).fetchall()
        if len(rows) < 50:
            raise ValueError("Run neighbors.py with everyday.txt first")
        vectors = np.frombuffer(b"".join(row[0] for row in rows), dtype="<f4").reshape(
            len(rows), 384
        )
        index = faiss.IndexFlatIP(384)
        index.add(vectors)
        queries = vectors[:128]
        start = perf_counter()
        scores, _ = index.search(queries, 50)
        elapsed = perf_counter() - start
        start = perf_counter()
        baseline = np.sort(queries @ vectors.T)[:, -50:][:, ::-1]
        baseline_time = perf_counter() - start
        np.testing.assert_allclose(scores, baseline, atol=2e-5)
        print(
            lang,
            len(rows),
            "vectors, Top-50 verified, ms FAISS / NumPy",
            round(1000 * elapsed, 2),
            round(1000 * baseline_time, 2),
        )


def vectors_for(db, lang, lemma, fragment):
    rows = db.execute(
        """SELECT vector FROM senses JOIN embeddings ON id=sense
        WHERE lang=? AND lemma=? AND instr(gloss,?)>0""",
        (lang, lemma, fragment),
    ).fetchall()
    if not rows:
        raise ValueError(f"Missing {lemma} probe. Build with everyday.txt first.")
    return np.frombuffer(b"".join(row[0] for row in rows), dtype="<f4").reshape(len(rows), 384)


if __name__ == "__main__":
    faiss.omp_set_num_threads(4)
    with closing(sqlite3.connect((DATA / "lexicon.sqlite").as_uri() + "?mode=ro", uri=True)) as db:
        check(db)
