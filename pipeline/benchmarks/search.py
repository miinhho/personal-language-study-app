"""Compare in-memory inner-product searches on the same SQLite embeddings."""

import argparse
import json
import os
import sqlite3
from contextlib import closing
from itertools import batched
from time import perf_counter

from study_pipeline.sources import DATA

if __name__ == "__main__":
    # Set before NumPy or FAISS loads its BLAS runtime.
    for name in ("OMP_NUM_THREADS", "OPENBLAS_NUM_THREADS", "MKL_NUM_THREADS", "BLIS_NUM_THREADS"):
        os.environ[name] = "1"

import faiss
import numpy as np

from study_pipeline.validation import is_compact, matrix

SEED = 42
M = 16
EPS = 1e-6


def load(db, lang):
    count, total = db.execute(
        """SELECT count(e.sense),count(*) FROM senses s
           LEFT JOIN embeddings e ON e.sense=s.id WHERE s.lang=?""",
        (lang,),
    ).fetchone()
    rows = db.execute(
        """SELECT e.vector FROM embeddings e JOIN senses s ON s.id=e.sense
           WHERE s.lang=? ORDER BY e.sense""",
        (lang,),
    )
    vectors = np.empty((count, 384), dtype="<f4")
    compact = is_compact(db)
    offset = 0
    for batch in batched(rows, 2048):
        vectors[offset : offset + len(batch)] = matrix([blob for (blob,) in batch], compact=compact)
        offset += len(batch)
    if offset != count:
        raise ValueError(f"{lang}: embedding count changed during load")
    return vectors, total


def direct(vectors, queries, limit):
    scores = queries @ vectors.T
    hits = np.argpartition(scores, -limit, axis=1)[:, -limit:]
    order = np.argsort(-np.take_along_axis(scores, hits, axis=1), axis=1)
    return np.take_along_axis(hits, order, axis=1)


def recall(scores, hits, k):
    # The caller masks the query's own row. Distinct ties can only fill
    # the remaining slots, never replace a strictly better missing hit.
    cutoff = np.partition(scores, -k)[-k]
    required = np.count_nonzero(scores > cutoff + EPS)
    found = scores[hits]
    better = np.count_nonzero(found > cutoff + EPS)
    tied = np.count_nonzero(np.abs(found - cutoff) <= EPS)
    return (better + min(tied, k - required)) / k


def measure(search, queries, batch_size):
    search(queries[:1])
    elapsed = []
    for q in queries:
        start = perf_counter()
        search(q[None, :])
        elapsed.append((perf_counter() - start) * 1000)
    search(queries[:batch_size])
    start = perf_counter()
    batches = [search(queries[i : i + batch_size]) for i in range(0, len(queries), batch_size)]
    seconds = perf_counter() - start
    timings = {
        "p50_ms": round(float(np.percentile(elapsed, 50)), 4),
        "p95_ms": round(float(np.percentile(elapsed, 95)), 4),
        "p99_ms": round(float(np.percentile(elapsed, 99)), 4),
        "batch_qps": round(len(queries) / seconds, 2),
    }
    return timings, np.concatenate(batches)


def indexed(vectors, queries, args, graph):
    start = perf_counter()
    if graph:
        index = faiss.IndexHNSWFlat(vectors.shape[1], M, faiss.METRIC_INNER_PRODUCT)
        index.hnsw.efConstruction = 100
        index.hnsw.efSearch = max(64, args.k + 1)
    else:
        index = faiss.IndexFlatIP(vectors.shape[1])
    index.add(vectors)
    build = perf_counter() - start
    size = vectors.nbytes
    if graph:
        h = index.hnsw
        size += 4 * (h.neighbors.size() + h.levels.size()) + 8 * h.offsets.size()
    metrics, hits = measure(lambda q: index.search(q, args.k + 1)[1], queries, args.batch)
    metrics.update(build_s=round(build, 4), index_bytes=size)
    return metrics, hits


def benchmark(vectors, args):
    if len(vectors) <= args.k:
        raise ValueError(f"Need more than {args.k} embedded senses")
    ids = np.random.default_rng(SEED).choice(
        len(vectors), min(args.queries, len(vectors)), replace=False
    )
    queries = vectors[ids]
    baseline, exact = measure(lambda q: direct(vectors, q, args.k + 1), queries, args.batch)
    baseline.update(build_s=0, index_bytes=0)
    results = {
        "numpy": (baseline, exact),
        "flat": indexed(vectors, queries, args, False),
        "hnsw": indexed(vectors, queries, args, True),
    }
    for metrics, _ in results.values():
        metrics["recall_at_k"] = 0.0
    # Match NumPy's measured batch shape. Single-vector BLAS kernels can
    # accumulate float32 products in a different order near the cutoff.
    for start in range(0, len(ids), args.batch):
        batch = queries[start : start + args.batch] @ vectors.T
        for i, scores in enumerate(batch, start):
            scores[ids[i]] = -np.inf
            for metrics, hits in results.values():
                row = hits[i]
                other = row[(row >= 0) & (row != ids[i])][: args.k]
                metrics["recall_at_k"] += recall(scores, np.unique(other), args.k) / len(ids)
    for metrics, _ in results.values():
        metrics["recall_at_k"] = round(metrics["recall_at_k"], 6)
    return {name: metrics for name, (metrics, _) in results.items()}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--queries", type=int, default=256)
    parser.add_argument("--batch", type=int, default=32)
    parser.add_argument("--k", type=int, default=20)
    args = parser.parse_args()
    if min(args.queries, args.batch, args.k) < 1:
        parser.error("queries, batch and k must be positive")
    faiss.omp_set_num_threads(1)
    path = DATA / "lexicon.sqlite"
    for lang in ("en", "ja"):
        with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
            vectors, total = load(db, lang)
        report = dict(
            lang=lang,
            senses=total,
            vectors=len(vectors),
            matrix_bytes=vectors.nbytes,
            queries=min(args.queries, len(vectors)),
            batch=args.batch,
            k=args.k,
            seed=SEED,
            numpy_version=np.__version__,
            faiss_version=faiss.__version__,
            results=benchmark(vectors, args),
        )
        print(json.dumps(report), flush=True)
        del vectors


if __name__ == "__main__":
    main()
