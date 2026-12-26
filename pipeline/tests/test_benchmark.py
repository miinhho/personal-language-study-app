import sqlite3
from contextlib import closing

import numpy as np
import pytest

from benchmarks.search import load


def test_benchmark_rejects_extra_bytes_after_valid_vector():
    vector = np.zeros(384, dtype="<f4")
    vector[0] = 1
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript("""
            CREATE TABLE senses(id,lang);
            CREATE TABLE embeddings(sense,vector);
            INSERT INTO senses VALUES ('a','en'),('b','en');
        """)
        db.execute("INSERT INTO embeddings VALUES('a',?)", (vector.tobytes(),))
        vectors, total = load(db, "en")
        assert total == 2
        np.testing.assert_array_equal(vectors, vector[None, :])
        db.execute("INSERT INTO embeddings VALUES('b',?)", (vector.tobytes() + b"\x00",))
        with pytest.raises(ValueError, match="384"):
            load(db, "en")
