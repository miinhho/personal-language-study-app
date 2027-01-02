import sqlite3
from contextlib import closing

import numpy as np
import pytest

from benchmarks.inputs import compare
from benchmarks.search import load
from study_pipeline.lexicon import SCHEMA


def test_shared_lemma_ties_and_each_cue_uses_its_best_matching_sense():
    class Encoder:
        def embed(self, texts):
            return [np.array([1, 0]) if text == "money" else np.array([0, 1]) for text in texts]

    a, b = ("bank", "money"), ("bank", "river")
    cases = [(a, b, [("deposit", "money"), ("deposit", "river")]), (b, a, [("shore", "river")])]
    assert compare(Encoder(), cases, lambda row: row[0]) == (0, 2)
    assert compare(Encoder(), cases, lambda row: row[1]) == (1, 1)


@pytest.mark.parametrize(("version", "dtype"), [(0, "<f4"), (2, "<f2")])
def test_benchmark_rejects_extra_bytes_after_valid_vector(version, dtype):
    vector = np.zeros(384, dtype=dtype)
    vector[0] = 1
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        db.execute(f"PRAGMA user_version={version}")
        db.execute(
            "INSERT INTO senses VALUES ('a','en','one','first',''),('b','en','two','second','')"
        )
        db.execute("INSERT INTO embeddings VALUES('a',?)", (vector.tobytes(),))
        vectors, total = load(db, "en")
        assert total == 2
        np.testing.assert_array_equal(vectors, vector[None, :])
        db.execute("INSERT INTO embeddings VALUES('b',?)", (vector.tobytes() + b"\x00",))
        with pytest.raises(ValueError, match="384"):
            load(db, "en")
