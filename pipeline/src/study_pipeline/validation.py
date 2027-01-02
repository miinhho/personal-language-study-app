"""Publication invariants for the PC read-only SQLite dictionary."""

from itertools import batched, groupby
from operator import itemgetter

import numpy as np

from .packing import STORAGE_VERSION


def is_compact(db):
    return db.execute("PRAGMA user_version").fetchone() == (STORAGE_VERSION,)


def score_tolerance(compact):
    # Two unit vectors rounded to binary16 (relative error <= 2**-11)
    # and renormalized. Allow the original FAISS comparison margin too.
    return 1.1e-3 if compact else 2e-5


def matrix(blobs, *, compact=False, dtype=np.float32):
    storage = np.dtype("<f2" if compact else "<f4")
    if any(not isinstance(blob, bytes) or len(blob) != 384 * storage.itemsize for blob in blobs):
        raise ValueError(f"Expected 384 {storage} values per embedding")
    vectors = (
        np.frombuffer(b"".join(blobs), dtype=storage)
        .reshape(len(blobs), 384)
        .astype(dtype, copy=False)
    )
    squared = np.einsum("ij,ij->i", vectors, vectors)
    if not np.allclose(squared, 1.0, atol=1.1e-3 if compact else 4e-5, rtol=0):
        raise ValueError("Nonfinite or unnormalized embedding")
    if compact:
        vectors = vectors / np.sqrt(squared[:, None])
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
        rows = db.execute("SELECT source,target,kind FROM relations ORDER BY source")
    else:
        rows = db.execute(
            """SELECT source,target,kind FROM relations
            WHERE source IN (SELECT id FROM senses WHERE lang=?) AND kind='embedding'
            ORDER BY source""",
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


def check_scores(db, lang, rows, vectors, *, compact=False):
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
        stale = ~np.isclose(actual, saved, atol=score_tolerance(compact), rtol=0)
        if stale.any():
            i = int(np.argmax(stale))
            raise ValueError(f"Stale neighbor score for {sources[i]} -> {targets[i]}")
        count += len(batch)
    print(lang, len(rows), "vectors,", count, "neighbor scores verified")


def check_sample(db, rows, vectors, *, compact=False):
    """Compare saved edges to exhaustive cosine scores, allowing ties near the cutoff."""
    tolerance = score_tolerance(compact)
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
            if abs(score - values[j]) > tolerance:
                raise ValueError(f"Stale neighbor score for {source}")
            stored[rows[j][1]] = score
        cutoff = min(stored.values())
        for j in np.flatnonzero(values > cutoff + tolerance):
            other = rows[j][1]
            if other != lemma and values[j] > stored.get(other, cutoff) + tolerance:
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
    compact = is_compact(db)
    for batch in batched(db.execute("SELECT vector FROM embeddings"), 2048):
        matrix([v for (v,) in batch], compact=compact)
