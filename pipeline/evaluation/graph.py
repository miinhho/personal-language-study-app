"""Verify every stored cosine and sample the full search for omitted neighbors."""

from itertools import batched

import numpy as np

from study_pipeline.validation import check_sample, check_scores, is_compact, matrix


def load_vectors(db, lang):
    # Keep a single copy of the matrix for score, rank and retrieval checks.
    rows = db.execute("SELECT id,lemma FROM senses WHERE lang=? ORDER BY id", (lang,)).fetchall()
    if not rows:
        raise ValueError(f"No {lang} embeddings")
    positions = {row[0]: i for i, row in enumerate(rows)}
    vectors = np.empty((len(rows), 384), dtype="<f4")
    # Scan BLOBs in disk order. Sorting by the text ID may spill the entire
    # embedding table to disk, and indexed lookups read one page per sense.
    compact = is_compact(db)
    count = 0
    selected = (
        (positions[sid], blob)
        for sid, blob in db.execute("SELECT sense, vector FROM embeddings")
        if sid in positions
    )
    for batch in batched(selected, 2048):
        indices, blobs = zip(*batch, strict=True)
        vectors[list(indices)] = matrix(blobs, compact=compact)
        count += len(batch)
    if count != len(rows):
        raise ValueError(f"Incomplete {lang} embeddings")
    return rows, vectors


def check_graph(db, lang):
    rows, vectors = load_vectors(db, lang)
    compact = is_compact(db)
    check_scores(db, lang, rows, vectors, compact=compact)
    check_sample(db, rows, vectors, compact=compact)
    return rows, vectors
