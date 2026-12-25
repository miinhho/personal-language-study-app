import sqlite3
from contextlib import closing

import numpy as np
import pytest

from lexicon import SCHEMA
from neighbors import candidates, edges, enrich


def test_cosine_neighbors_ignore_self_and_duplicated_spellings():
    rows = [("1", "same", "a"), ("2", "same", "b"), ("3", "next", "c"), ("4", "last", "d")]
    vectors = np.array([[1, 0], [1, 0], [0.8, 0.6], [0, 1]], dtype=np.float32)
    found = list(edges(rows, vectors, 2))
    assert [(src, dst) for src, dst, _ in found[:2]] == [("1", "3"), ("1", "4")]
    assert found[0][2] == pytest.approx(0.8)
    assert len(found) == 8


def test_only_dictionary_edges_expand_candidates_and_failed_update_rolls_back():
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        with db:
            db.executemany(
                "INSERT INTO senses VALUES(?,'en',?,'example','')", [(n, n) for n in "abcd"]
            )
            db.executemany(
                "INSERT INTO relations VALUES(?,?,?,1.0)",
                [("a", "b", "synonym"), ("a", "c", "embedding"), ("b", "d", "hypernym")],
            )
            assert [row[0] for row in candidates(db, "en", ["a"])] == ["a", "b"]
        with pytest.raises(ValueError, match="No matching"), db:
            enrich(db, None, ["not found"], 3)
        assert db.execute("SELECT count(*) FROM relations WHERE kind='embedding'").fetchone() == (
            1,
        )
