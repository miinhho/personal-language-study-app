"""Verify every stored cosine and sample the full search for omitted neighbors."""

from itertools import batched

import numpy as np

from study_pipeline.validation import check_sample, check_scores, stored_matrix


def load_vectors(db, lang):
    # Keep a single copy of the matrix for score, rank and retrieval checks.
    count = db.execute("SELECT count(*) FROM senses WHERE lang=?", (lang,)).fetchone()[0]
    if not count:
        raise ValueError(f"No {lang} embeddings")
    vectors = np.empty((count, 384), dtype="<f4")
    rows = []
    # Stream in integer ID order, avoiding a sort of all vector BLOBs.
    embeddings = db.execute(
        """SELECT s.id,s.lemma,e.vector FROM senses s NOT INDEXED
           LEFT JOIN embeddings e ON e.sense=s.id WHERE s.lang=? ORDER BY s.id""",
        (lang,),
    )
    for batch in batched(embeddings, 2048):
        offset = len(rows)
        rows.extend((sid, lemma) for sid, lemma, _ in batch)
        blobs = [blob for _, _, blob in batch]
        if None in blobs:
            raise ValueError(f"Incomplete {lang} embeddings")
        vectors[offset : len(rows)] = stored_matrix(blobs)
    if len(rows) != count:
        raise ValueError(f"Incomplete {lang} embeddings")
    return rows, vectors


def check_graph(db, lang):
    rows, vectors = load_vectors(db, lang)
    check_scores(db, lang, rows, vectors)
    check_sample(db, rows, vectors)
    return rows, vectors
