"""Publication invariants for the PC read-only SQLite dictionary."""

from itertools import batched, groupby
from operator import itemgetter

import numpy as np


def matrix(blobs):
    if any(not isinstance(blob, bytes) or len(blob) != 384 * 4 for blob in blobs):
        raise ValueError("Expected 384 float32 values per embedding")
    vectors = np.frombuffer(b"".join(blobs), dtype="<f4").reshape(len(blobs), 384)
    if not np.allclose(np.linalg.norm(vectors, axis=1), 1.0, atol=1e-5):
        raise ValueError("Nonfinite or unnormalized embedding")
    return vectors


def check_neighbors(db, expected_k=None, *, only=None):
    # Start at senses. A missing embedding with no edges must fail too.
    senses = {
        sid: (lang, lemma)
        for sid, lang, lemma in db.execute(
            "SELECT id,lang,lemma FROM senses WHERE ?1 IS NULL OR lang=?1", (only,)
        )
    }
    if db.execute(
        """SELECT 1 FROM senses s LEFT JOIN embeddings e ON e.sense=s.id
                     WHERE (?1 IS NULL OR s.lang=?1) AND e.sense IS NULL LIMIT 1""",
        (only,),
    ).fetchone():
        raise ValueError("Incomplete embeddings")
    counts = {}
    if expected_k is not None:
        for lang, n in db.execute("SELECT lang,count(DISTINCT lemma) FROM senses GROUP BY lang"):
            counts[lang] = min(expected_k, n - 1)
    # Scan in primary key order instead of millions of independent target lookups.
    if only is None:
        rows = db.execute("SELECT source,target,kind FROM relations ORDER BY source,kind,target")
    else:
        rows = db.execute(
            """SELECT source,target,kind FROM relations
            WHERE source IN (SELECT id FROM senses WHERE lang=?) AND kind='embedding'
            ORDER BY source,kind,target""",
            (only,),
        )
    seen = set()
    for source, links in groupby(rows, itemgetter(0)):
        lang, lemma = senses[source]
        spellings = set()
        for _, target, kind in links:
            if target not in senses:
                raise ValueError("Invalid relation target")
            language, other = senses[target]
            if language != lang:
                raise ValueError("Invalid relation")
            if kind == "embedding":
                if other == lemma or other in spellings:
                    raise ValueError(f"Incomplete or duplicate {lang} neighbors")
                spellings.add(other)
        if not spellings:
            raise ValueError(f"Incomplete {lang} neighbors")
        if len(spellings) != counts.setdefault(lang, len(spellings)):
            if expected_k is None:
                raise ValueError(f"Incomplete {lang} neighbors")
            raise ValueError(f"Unexpected {lang} neighbor count: {len(spellings)}")
        seen.add(source)
    if len(seen) != len(senses):
        raise ValueError("Incomplete neighbors")


def check_scores(db, lang, rows, vectors):
    positions = {row[0]: i for i, row in enumerate(rows)}
    edges = db.execute(
        """SELECT source,target,score FROM relations
           WHERE source IN (SELECT id FROM senses WHERE lang=?) AND kind='embedding'""",
        (lang,),
    )
    count = 0
    for batch in batched(edges, 4096):
        sources, targets, saved = zip(*batch, strict=True)
        src = [positions[sid] for sid in sources]
        dst = [positions[sid] for sid in targets]
        actual = np.einsum("ij,ij->i", vectors[src], vectors[dst])
        stale = ~np.isclose(actual, saved, atol=2e-5, rtol=0)
        if stale.any():
            i = int(np.argmax(stale))
            raise ValueError(f"Stale neighbor score for {sources[i]} -> {targets[i]}")
        count += len(batch)
    print(lang, len(rows), "vectors,", count, "neighbor scores verified")


def check_sample(db, rows, vectors):
    """Compare saved edges to exhaustive cosine scores, allowing ties near the cutoff."""
    indices = np.linspace(0, len(rows) - 1, min(16, len(rows)), dtype=int)
    scores = vectors[indices] @ vectors.T
    positions = {row[0]: i for i, row in enumerate(rows)}
    for i, values in zip(indices, scores, strict=True):
        source, lemma = rows[i][:2]
        hits = db.execute(
            """SELECT target,score FROM relations
                         WHERE source=? AND kind='embedding'""",
            (source,),
        ).fetchall()
        if not hits:
            raise ValueError("Incomplete neighbors")
        stored = {}
        for target, score in hits:
            j = positions[target]
            if abs(score - values[j]) > 2e-5:
                raise ValueError(f"Stale neighbor score for {source}")
            stored[rows[j][1]] = score
        cutoff = min(stored.values())
        for j in np.flatnonzero(values > cutoff + 2e-5):
            other = rows[j][1]
            if other != lemma and values[j] > stored.get(other, cutoff) + 2e-5:
                raise ValueError(f"Missing better neighbor for {source}")


def validate(db, k):
    if (
        db.execute("PRAGMA integrity_check").fetchone() != ("ok",)
        or db.execute("PRAGMA foreign_key_check").fetchone()
    ):
        raise ValueError("Corrupt graph")
    check_neighbors(db, k)
    missing = db.execute("""SELECT s.id FROM senses s LEFT JOIN usage_hints h ON h.sense=s.id
                            WHERE h.sense IS NULL LIMIT 1""").fetchone()
    if missing:
        raise ValueError(f"Missing usage hints for {missing[0]}")
    for batch in batched(db.execute("SELECT vector FROM embeddings"), 2048):
        matrix([v for (v,) in batch])
