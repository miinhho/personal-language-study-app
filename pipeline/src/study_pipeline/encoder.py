"""Local multilingual E5 inference."""

from functools import cached_property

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
