"""Local multilingual E5 inference and resumable input-keyed cache."""

import sqlite3
from contextlib import closing, contextmanager
from functools import cached_property
from hashlib import sha256
from itertools import batched

import faiss
import numpy as np
from tokenizers import Tokenizer

from .sources import DATA, EMBEDDER, prepare

BATCH = 32
# query-v1 fixes the prefix, padding, truncation, masked pooling and normalization.
# A change to any of these settings needs a fresh cache namespace.
ENCODING = "query-v1"


def encoder_id():
    return ENCODING + ":" + EMBEDDER["model.onnx"][1] + EMBEDDER["tokenizer.json"][1]


class Encoder:
    def __init__(self, *, fetch=False):
        self.fetch = fetch

    @cached_property
    def resources(self):
        if self.fetch:
            prepare(EMBEDDER)
        return DATA

    @cached_property
    def session(self):
        # Device discovery belongs to inference, not CLI input validation.
        import onnxruntime as ort

        options = ort.SessionOptions()
        options.intra_op_num_threads = 4
        return ort.InferenceSession(
            str(self.resources / "model.onnx"), options, providers=["CPUExecutionProvider"]
        )

    @cached_property
    def tokenizer(self):
        tokenizer = Tokenizer.from_file(str(self.resources / "tokenizer.json"))
        tokenizer.enable_padding(pad_id=1, pad_token="<pad>")
        tokenizer.enable_truncation(max_length=128)
        return tokenizer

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


def cache_key(text: str):
    return sha256((encoder_id() + text).encode()).hexdigest()


def checksum(key, vector):
    return sha256(key.encode() + vector).digest()


CACHE_ID = int.from_bytes(b"SVEC")


@contextmanager
def open_cache(path):
    if path.is_symlink():
        raise ValueError(f"Not a standalone encoder cache: {path}")
    new = not path.exists()
    with closing(sqlite3.connect(path)) as db:
        if new:
            db.execute(f"PRAGMA application_id={CACHE_ID}")
        else:
            objects = set(
                db.execute("SELECT type,name FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'")
            )
            if db.execute("PRAGMA application_id").fetchone() != (CACHE_ID,) or objects - {
                ("table", "vectors")
            }:
                raise ValueError(f"Not a standalone encoder cache: {path}")
        yield db


def encode(cache, model, rows):
    """Cache the full precision used by the neighbor search, keyed by encoder input."""
    cache.execute("""CREATE TABLE IF NOT EXISTS vectors(
        key TEXT PRIMARY KEY, vector BLOB NOT NULL, checksum BLOB NOT NULL)""")
    vectors = np.empty((len(rows), 384), dtype="<f4")
    # Sort by length to limit padding. Each committed block survives an interrupted build.
    order = sorted(range(len(rows)), key=lambda i: len(rows[i][2]))
    for block in batched(order, 512):
        texts = [f"{rows[i][1]}: {rows[i][2]}" for i in block]
        keys = [cache_key(t) for t in texts]
        found = {}
        params = ",".join("?" for _ in keys)
        for key, blob, saved in cache.execute(
            f"SELECT key,vector,checksum FROM vectors WHERE key IN ({params})", keys
        ):
            if isinstance(blob, bytes) and len(blob) == 1536 and checksum(key, blob) == saved:
                found[key] = blob
        missing = {key: text for key, text in zip(keys, texts, strict=True) if key not in found}
        if missing and model is None:
            raise ValueError("Missing verified vectors, inference required")
        for batch in batched(missing, BATCH):
            encoded = model.embed([missing[key] for key in batch])
            for key, v in zip(batch, encoded, strict=True):
                found[key] = v.astype("<f4").tobytes()
        batch_vectors = np.frombuffer(b"".join(found[key] for key in keys), dtype="<f4").reshape(
            len(keys), 384
        )
        if not np.allclose(np.linalg.norm(batch_vectors, axis=1), 1.0, atol=1e-5):
            raise ValueError("Invalid cached embedding")
        vectors[list(block)] = batch_vectors
        if missing:
            with cache:
                cache.executemany(
                    "INSERT OR REPLACE INTO vectors VALUES(?,?,?)",
                    ((key, found[key], checksum(key, found[key])) for key in missing),
                )
    return vectors
