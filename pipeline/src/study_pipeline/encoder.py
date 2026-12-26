"""Local multilingual E5 inference and resumable input-keyed cache."""

from functools import cached_property
from hashlib import sha256
from itertools import batched

import faiss
import numpy as np
from tokenizers import Tokenizer

from .sources import DATA, EMBEDDER
from .validation import matrix

BATCH = 32


class Encoder:
    @cached_property
    def session(self):
        # Device discovery belongs to inference, not CLI input validation.
        import onnxruntime as ort

        options = ort.SessionOptions()
        options.intra_op_num_threads = 4
        return ort.InferenceSession(
            str(DATA / "model.onnx"), options, providers=["CPUExecutionProvider"]
        )

    @cached_property
    def tokenizer(self):
        tokenizer = Tokenizer.from_file(str(DATA / "tokenizer.json"))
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
    identity = "query-v1:" + EMBEDDER["model.onnx"][1] + EMBEDDER["tokenizer.json"][1]
    return sha256((identity + text).encode()).hexdigest()


def encode(cache, model, rows):
    cache.execute("CREATE TABLE IF NOT EXISTS vectors(key TEXT PRIMARY KEY, vector BLOB NOT NULL)")
    vectors = np.empty((len(rows), 384), dtype="<f4")
    # Sort by length to limit padding. Each committed block survives an interrupted build.
    order = sorted(range(len(rows)), key=lambda i: len(rows[i][2]))
    for block in batched(order, 512):
        texts = [f"{rows[i][1]}: {rows[i][2]}" for i in block]
        keys = [cache_key(t) for t in texts]
        params = ",".join("?" for _ in keys)
        found = dict(cache.execute(f"SELECT key,vector FROM vectors WHERE key IN ({params})", keys))
        if found:
            try:
                matrix(list(found.values()))
            except ValueError:
                # Isolate damaged rows only when a block fails the vectorized check.
                for key, blob in list(found.items()):
                    try:
                        matrix([blob])
                    except ValueError:
                        del found[key]
        missing = {key: text for key, text in zip(keys, texts, strict=True) if key not in found}
        for batch in batched(missing, BATCH):
            encoded = model.embed([missing[key] for key in batch])
            for key, v in zip(batch, encoded, strict=True):
                found[key] = v.astype("<f4").tobytes()
        vectors[list(block)] = matrix([found[key] for key in keys])
        if missing:
            with cache:
                cache.executemany(
                    "INSERT OR REPLACE INTO vectors VALUES(?,?)",
                    ((key, found[key]) for key in missing),
                )
    return vectors
