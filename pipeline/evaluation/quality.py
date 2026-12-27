"""Check local real-data ingestion, semantic contrasts and retrieval accuracy."""

import argparse
import sqlite3
from contextlib import closing
from pathlib import Path
from time import perf_counter

import faiss
import numpy as np

from study_pipeline.neighbors import DEFAULT_K
from study_pipeline.sources import DATA
from study_pipeline.validation import check_neighbors, matrix

from .contrasts import HELD_OUT, PAIRS
from .graph import check_graph, load_vectors


def contrast(db, lang, term, cue, positive, negative):
    # A cue can itself be polysemous. The graph keeps only its highest
    # scoring sense for a given source, so compare the same maxima here.
    cue_rows = db.execute(
        """SELECT vector FROM senses LEFT JOIN embeddings ON id=sense
           WHERE lang=? AND lemma=?""",
        (lang, cue),
    ).fetchall()
    if not cue_rows or any(blob is None for (blob,) in cue_rows):
        raise ValueError(f"Missing {lang} cue: {cue}")
    contexts = matrix([row[0] for row in cue_rows])
    sources = []
    stored = []
    for keyword in (positive, negative):
        matches = db.execute(
            """SELECT id,vector FROM senses LEFT JOIN embeddings ON id=sense
               WHERE lang=? AND lemma=? AND instr(gloss,?)>0""",
            (lang, term, keyword),
        ).fetchall()
        if len(matches) != 1:
            raise ValueError(
                f"Expected one embedded {term} sense for {keyword}, got {len(matches)}"
            )
        source, blob = matches[0]
        if blob is None:
            raise ValueError(f"Missing vector for {source}")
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


def ranks(db, lang, terms, cues, queries, scores, *, corpus=None):
    # Compute ranks independently of FAISS and of the stored k. Count distinct
    # non-self spellings. Scores within 1e-6 share the better rank, so a tie
    # at the k-th spelling may have lower recall in the stored graph.
    rows, vectors = load_vectors(db, lang) if corpus is None else corpus
    ranks = []
    for start in range(0, len(queries), 16):
        above = queries[start : start + 16] @ vectors.T > scores[start : start + 16, None] + 1e-6
        for i, mask in enumerate(above, start):
            better = {rows[j][1] for j in np.flatnonzero(mask)}
            ranks.append(1 + len(better.difference((terms[i], cues[i]))))
    return np.array(ranks)


def evaluate(db, lang, pairs, *, enforce=True, corpus=None):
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
        corpus=corpus,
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
    if enforce and raw.sum() <= len(cases) // 2:
        raise ValueError(f"{lang} contrasts do not beat the fixed-sense baseline")


def check(db):
    check_neighbors(db, DEFAULT_K)

    for lang, pairs in PAIRS.items():
        corpus = check_graph(db, lang)
        print(lang, "reference")
        evaluate(db, lang, pairs, corpus=corpus)
        print(lang, "held-out")
        evaluate(db, lang, HELD_OUT[lang], enforce=False, corpus=corpus)
        vectors = corpus[1]
        if len(vectors) < 50:
            raise ValueError(f"Too few {lang} vectors for top-50 verification")
        index = faiss.IndexFlatIP(384)
        index.add(vectors)
        queries = vectors[np.linspace(0, len(vectors) - 1, min(len(vectors), 128), dtype=int)]
        start = perf_counter()
        scores, hits = index.search(queries, 50)
        elapsed = perf_counter() - start
        start = perf_counter()
        baseline = []
        for offset in range(0, len(queries), 16):
            batch = queries[offset : offset + 16] @ vectors.T
            found = np.take_along_axis(batch, hits[offset : offset + 16], axis=1)
            np.testing.assert_allclose(found, scores[offset : offset + 16], atol=2e-5)
            batch.partition(-50, axis=1)
            baseline.extend(np.sort(batch[:, -50:])[:, ::-1])
            del batch
        baseline_time = perf_counter() - start
        np.testing.assert_allclose(scores, baseline, atol=2e-5)
        print(
            lang,
            len(vectors),
            "vectors, Top-50 verified, ms FAISS / NumPy",
            round(1000 * elapsed, 2),
            round(1000 * baseline_time, 2),
        )
        del corpus, vectors, index


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lexicon", type=Path, default=DATA / "lexicon.sqlite")
    path = parser.parse_args().lexicon.resolve(strict=True)
    faiss.omp_set_num_threads(4)
    with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
        check(db)
