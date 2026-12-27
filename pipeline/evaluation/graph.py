"""Verify every stored cosine and sample the full search for omitted neighbors."""

from itertools import batched

import numpy as np

from study_pipeline.validation import check_sample, matrix


def load_vectors(db, lang):
    # Keep a single copy of the matrix for score, rank and retrieval checks.
    rows = db.execute("SELECT id,lemma FROM senses WHERE lang=? ORDER BY id", (lang,)).fetchall()
    if not rows:
        raise ValueError(f"No {lang} embeddings")
    positions = {row[0]: i for i, row in enumerate(rows)}
    vectors = np.empty((len(rows), 384), dtype="<f4")
    # Scan BLOBs in disk order. Sorting by the text ID may spill the entire
    # embedding table to disk, and indexed lookups read one page per sense.
    count = 0
    selected = (
        (positions[sid], blob)
        for sid, blob in db.execute("SELECT sense, vector FROM embeddings")
        if sid in positions
    )
    for batch in batched(selected, 2048):
        indices, blobs = zip(*batch, strict=True)
        vectors[list(indices)] = matrix(blobs)
        count += len(batch)
    if count != len(rows):
        raise ValueError(f"Incomplete {lang} embeddings")
    return rows, vectors


def check_graph(db, lang):
    rows, vectors = load_vectors(db, lang)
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
    check_sample(db, rows, vectors)
    return rows, vectors
