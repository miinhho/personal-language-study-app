"""Materialize cosine neighbours for a study vocabulary or the entire dictionary."""

import argparse
import sqlite3
from contextlib import closing
from itertools import batched
from pathlib import Path
from time import perf_counter

import faiss
import numpy as np
import onnxruntime as ort
from tokenizers import Tokenizer

from lexicon import clean
from sources import DATA, EMBEDDER, prepare

BATCH = 32
DEFAULT_K = 20


class Encoder:
    def __init__(self):
        prepare(EMBEDDER)
        options = ort.SessionOptions()
        options.intra_op_num_threads = 4
        self.session = ort.InferenceSession(
            str(DATA / "model.onnx"), options, providers=["CPUExecutionProvider"]
        )
        self.tokenizer = Tokenizer.from_file(str(DATA / "tokenizer.json"))
        self.tokenizer.enable_padding(pad_id=1, pad_token="<pad>")
        self.tokenizer.enable_truncation(max_length=128)

    def embed(self, texts: list[str]):
        batch = self.tokenizer.encode_batch(["query: " + t for t in texts])
        ids = np.asarray([item.ids for item in batch], dtype=np.int64)
        mask = np.asarray([item.attention_mask for item in batch], dtype=np.int64)
        (hidden,) = self.session.run(
            None, {"input_ids": ids, "attention_mask": mask, "token_type_ids": np.zeros_like(ids)}
        )
        # L2 normalisation cancels the per-row divisor of mean pooling.
        vectors = (hidden * mask[..., None].astype(np.float32)).sum(axis=1)
        faiss.normalize_L2(vectors)
        if not np.allclose(np.linalg.norm(vectors, axis=1), 1.0, atol=1e-5):
            raise ValueError("Invalid embedding")
        return vectors


def candidates(db, lang: str, lemmas: list[str] | None):
    if lemmas is None:
        return db.execute(
            "SELECT id,lemma,gloss FROM senses WHERE lang=? ORDER BY id", (lang,)
        ).fetchall()
    db.execute("CREATE TEMP TABLE IF NOT EXISTS selection(id TEXT PRIMARY KEY)")
    db.execute("DELETE FROM selection")
    db.executemany(
        """INSERT OR IGNORE INTO selection
           SELECT id FROM senses WHERE lang=?1 AND lemma=?2
           UNION ALL
           SELECT s.id FROM forms f JOIN senses s ON s.id=f.sense
           WHERE f.lemma=?2 AND f.ordinal>0 AND s.lang=?1""",
        [(lang, clean(x)) for x in lemmas],
    )
    # Expand the original set by one hop only. Earlier model output never
    # influences the vocabulary used to reproduce the next run.
    db.execute("""INSERT OR IGNORE INTO selection
        SELECT DISTINCT r.target FROM selection s CROSS JOIN relations r
        ON r.source=s.id WHERE r.kind!='embedding'""")
    return db.execute("""SELECT s.id,s.lemma,s.gloss FROM selection f
        CROSS JOIN senses s ON f.id=s.id ORDER BY f.id""").fetchall()


def encode(model, rows):
    # Group similar lengths to avoid padding every sequence to the longest gloss.
    order = sorted(range(len(rows)), key=lambda i: len(rows[i][2]))
    vectors = np.empty((len(rows), 384), dtype=np.float32)
    for batch in batched(order, BATCH):
        vectors[list(batch)] = model.embed([f"{rows[i][1]}: {rows[i][2]}" for i in batch])
    return vectors


def edges(rows, vectors, k):
    index = faiss.IndexFlatIP(vectors.shape[1])
    index.add(vectors)
    # Most queries have few repeated lemmas. Widen only the ambiguous rows
    # instead of paying the worst-case retrieval cost on every query.
    for start in range(0, len(rows), 256):
        pending = list(range(start, min(start + 256, len(rows))))
        limit = min(len(rows), 2 * k + 8)
        while pending:
            scores, indices = index.search(vectors[pending], limit)
            retry = []
            for i, hits, weights in zip(pending, indices, scores, strict=True):
                source, lemma, _ = rows[i]
                seen = {lemma}
                matches = []
                for j, score in zip(hits, weights, strict=True):
                    target, other, _ = rows[j]
                    if other in seen:
                        continue
                    seen.add(other)
                    matches.append((source, target, min(1.0, max(-1.0, float(score)))))
                    if len(matches) == k:
                        break
                if len(matches) == k or limit == len(rows):
                    yield from matches
                else:
                    retry.append(i)
            pending = retry
            limit = min(len(rows), 2 * limit)


def enrich(db, model, lemmas, k):
    db.execute("PRAGMA foreign_keys=ON")
    db.execute(
        "CREATE TABLE IF NOT EXISTS embeddings(sense TEXT PRIMARY KEY REFERENCES senses(id),vector BLOB NOT NULL)"
    )
    db.execute("DELETE FROM embeddings")
    db.execute("DELETE FROM relations WHERE kind='embedding'")
    db.executemany(
        "INSERT OR REPLACE INTO provenance VALUES(?,?,?)", [(k, *v) for k, v in EMBEDDER.items()]
    )
    total = 0
    for lang in ("en", "ja"):
        rows = candidates(db, lang, lemmas)
        if len(rows) < 2:
            continue
        total += len(rows)
        start = perf_counter()
        vectors = encode(model, rows)
        print(
            lang,
            "senses",
            len(rows),
            "encode seconds",
            round(perf_counter() - start, 2),
            flush=True,
        )
        db.executemany(
            "INSERT INTO embeddings VALUES(?,?)",
            ((row[0], v.astype("<f4").tobytes()) for row, v in zip(rows, vectors, strict=True)),
        )
        start = perf_counter()
        count = db.executemany(
            "INSERT INTO relations VALUES(?,?,'embedding',?)", edges(rows, vectors, k)
        ).rowcount
        print(
            lang,
            "edges",
            count,
            "index and write seconds",
            round(perf_counter() - start, 2),
            flush=True,
        )
    if total == 0:
        raise ValueError("No matching vocabulary with at least two senses in one language")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    scope = parser.add_mutually_exclusive_group(required=True)
    scope.add_argument("--vocabulary", type=Path, help="UTF-8 file, one lemma per line")
    scope.add_argument(
        "--all", action="store_true", help="CPU-intensive exact index for all senses"
    )
    parser.add_argument("-k", type=int, default=DEFAULT_K, choices=range(1, 51), metavar="1..50")
    args = parser.parse_args()
    lemmas = (
        args.vocabulary.read_text(encoding="utf-8-sig").splitlines() if args.vocabulary else None
    )
    faiss.omp_set_num_threads(4)
    with (
        closing(sqlite3.connect((DATA / "lexicon.sqlite").as_uri() + "?mode=rw", uri=True)) as db,
        db,
    ):
        enrich(db, Encoder(), lemmas, args.k)
