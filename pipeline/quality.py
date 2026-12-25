"""Check local real-data ingestion, semantic contrasts and retrieval accuracy."""

import sqlite3
from contextlib import closing
from itertools import batched
from time import perf_counter

import faiss
import numpy as np

from contrasts import PAIRS
from sources import DATA


def check_neighbors(db, expected_k=None):
    # Every source in a language has the same number of other spellings
    # available, even when k exceeds the vocabulary size.
    for lang, smallest, largest, most_edges, fewest_vectors in db.execute("""
        SELECT lang,min(spellings),max(spellings),max(edges),min(vectors)
        FROM (
            SELECT s.lang, count(DISTINCT t.lemma) AS spellings, count(r.target) AS edges,
                   count(v.sense) AS vectors
            FROM embeddings e JOIN senses s ON s.id=e.sense
            LEFT JOIN relations r ON r.source=s.id AND r.kind='embedding'
            LEFT JOIN senses t ON t.id=r.target
            LEFT JOIN embeddings v ON v.sense=r.target
            GROUP BY e.sense
        ) GROUP BY lang
    """):
        if smallest == 0 or len({smallest, largest, most_edges, fewest_vectors}) != 1:
            raise ValueError(f"Incomplete or duplicate {lang} neighbors")
        if expected_k is not None:
            (distinct,) = db.execute(
                """SELECT count(DISTINCT lemma) FROM embeddings e
                   CROSS JOIN senses s ON s.id=e.sense WHERE s.lang=?""",
                (lang,),
            ).fetchone()
            if smallest != min(expected_k, distinct - 1):
                raise ValueError(f"Unexpected {lang} neighbor count: {smallest}")


def matrix(blobs):
    if any(len(blob) != 384 * 4 for blob in blobs):
        raise ValueError("Expected 384 float32 values per embedding")
    vectors = np.frombuffer(b"".join(blobs), dtype="<f4").reshape(len(blobs), 384)
    if not np.allclose(np.linalg.norm(vectors, axis=1), 1.0, atol=1e-5):
        raise ValueError("Nonfinite or unnormalized embedding")
    return vectors


def contrast(db, lang, term, cue, positive, negative):
    # A cue can itself be polysemous. The graph keeps only its highest
    # scoring sense for a given source, so compare the same maxima here.
    cue_rows = db.execute(
        """SELECT vector FROM senses JOIN embeddings ON id=sense
           WHERE lang=? AND lemma=?""",
        (lang, cue),
    ).fetchall()
    if not cue_rows:
        raise ValueError(f"Missing {lang} cue: {cue}")
    contexts = matrix([row[0] for row in cue_rows])
    sources = []
    stored = []
    for keyword in (positive, negative):
        matches = db.execute(
            """SELECT id,vector FROM senses JOIN embeddings ON id=sense
               WHERE lang=? AND lemma=? AND instr(gloss,?)>0""",
            (lang, term, keyword),
        ).fetchall()
        if len(matches) != 1:
            raise ValueError(
                f"Expected one embedded {term} sense for {keyword}, got {len(matches)}"
            )
        source, blob = matches[0]
        sources.append(blob)
        match = db.execute(
            """SELECT score FROM relations JOIN senses ON id=target
               WHERE source=? AND kind='embedding' AND lemma=?""",
            (source, cue),
        ).fetchone()
        stored.append(match[0] if match else None)
    queries = matrix(sources)
    dense = (queries @ contexts.T).max(axis=1)
    for score, saved in zip(dense, stored, strict=True):
        if saved is not None and not np.isclose(saved, score, atol=2e-5):
            raise ValueError(f"Stale neighbor score: {term} / {cue}")
    hit = stored[0] is not None and (stored[1] is None or stored[0] > stored[1] + 1e-6)
    return queries, dense, hit


def ranks(db, lang, terms, cues, queries, scores):
    # Compute ranks independently of FAISS and of the stored k. Count distinct
    # non-self spellings. Scores within 1e-6 share the better rank, so a tie
    # at the k-th spelling may have lower recall in the stored graph.
    better = [set() for _ in terms]
    rows = db.execute(
        """SELECT lemma,vector FROM embeddings CROSS JOIN senses ON id=sense WHERE lang=?""",
        (lang,),
    )
    for batch in batched(rows, 2048):
        vectors = matrix([row[1] for row in batch])
        above = queries @ vectors.T > scores[:, None] + 1e-6
        for seen, mask in zip(better, above, strict=True):
            seen.update(batch[i][0] for i in np.flatnonzero(mask))
    return np.array(
        [
            1 + len(seen.difference((term, cue)))
            for seen, term, cue in zip(better, terms, cues, strict=True)
        ]
    )


def evaluate(db, lang, pairs):
    cases = []
    queries = []
    scores = []
    hits = 0
    for term, first, left, second, right in pairs:
        for cue, pos, neg in ((left, first, second), (right, second, first)):
            vectors, values, stored_hit = contrast(db, lang, term, cue, pos, neg)
            cases.append((term, cue))
            queries.extend(vectors)
            scores.extend(values)
            hits += stored_hit
    scores = np.asarray(scores)
    positions = ranks(
        db,
        lang,
        [term for term, _ in cases for _ in range(2)],
        [cue for _, cue in cases for _ in range(2)],
        np.stack(queries),
        scores,
    ).reshape(-1, 2)
    raw = scores[::2] > scores[1::2] + 1e-6
    for (term, cue), (pos, neg), win in zip(cases, positions, raw, strict=True):
        print(lang, term, cue, "rank + / -", pos, neg, "hit" if win else "miss")
    print(lang, "raw cosine contrasts", raw.sum(), "of", len(cases))
    print(lang, "stored contrasts", hits, "of", len(cases))
    for k in (3, 5, 10, 20):
        available = positions <= k
        wins = available[:, 0] & (~available[:, 1] | raw)
        print(
            lang,
            f"@{k} cue recall",
            available[:, 0].sum(),
            "contrasts",
            wins.sum(),
            "of",
            len(cases),
        )
    # A fixed choice of the same sense for every cue scores exactly half.
    if raw.sum() <= len(cases) // 2:
        raise ValueError(f"{lang} contrasts do not beat the fixed-sense baseline")


def check(db, expected_k=None):
    if (
        db.execute("PRAGMA integrity_check").fetchone() != ("ok",)
        or db.execute("PRAGMA foreign_key_check").fetchone()
    ):
        raise ValueError("Corrupt graph")
    if db.execute("""SELECT 1 FROM relations r JOIN senses s ON r.source=s.id
        JOIN senses t ON r.target=t.id WHERE s.lang<>t.lang OR (kind='embedding' AND s.lemma=t.lemma) LIMIT 1""").fetchone():
        raise ValueError("Invalid relation")
    check_neighbors(db, expected_k)

    for lang, pairs in PAIRS.items():
        evaluate(db, lang, pairs)
        rows = db.execute(
            """SELECT vector FROM embeddings JOIN senses ON sense=id
            WHERE lang=? ORDER BY id LIMIT 4096""",
            (lang,),
        ).fetchall()
        if len(rows) < 50:
            raise ValueError("Run neighbors.py with everyday.txt first")
        vectors = matrix([row[0] for row in rows])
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


if __name__ == "__main__":
    faiss.omp_set_num_threads(4)
    with closing(sqlite3.connect((DATA / "lexicon.sqlite").as_uri() + "?mode=ro", uri=True)) as db:
        check(db)
