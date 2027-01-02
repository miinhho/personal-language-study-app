import sqlite3
from contextlib import closing
from math import hypot

import numpy as np
import pytest

from evaluation.graph import check_graph
from study_pipeline.lexicon import SCHEMA

x, y = float(np.float16(0.8)), float(np.float16(0.6))
STRONG, WEAK = x / hypot(x, y), y / hypot(x, y)


@pytest.fixture
def graph():
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        db.execute("INSERT INTO relation_kinds VALUES(9,'embedding')")
        for sid, word, x, y in [
            ("a", "alpha", 1, 0),
            ("b", "beta", 0.8, 0.6),
            ("c", "gamma", 0.8, -0.6),
            ("d", "beta", 0.6, 0.8),
        ]:
            v = np.zeros(384, dtype="<f2")
            v[:2] = x, y
            row = db.execute("INSERT INTO senses VALUES(NULL,?,'en',?,?,'')", (sid, word, sid))
            db.execute("INSERT INTO embeddings VALUES(?,?)", (row.lastrowid, v.tobytes()))
        db.executemany(
            "INSERT INTO relations VALUES(?,?,9,16777216*?)",
            [(1, 2, STRONG), (2, 1, STRONG), (3, 1, STRONG), (4, 1, WEAK)],
        )
        yield db


def test_cutoff_ties_and_self_spellings_are_allowed(graph):
    check_graph(graph, "en")
    graph.execute("UPDATE relations SET target=3 WHERE source=1")
    check_graph(graph, "en")


def test_correct_score_for_weaker_sense_still_fails(graph):
    graph.execute("UPDATE relations SET target=4,score_scaled=16777216*? WHERE source=1", (WEAK,))
    with pytest.raises(ValueError, match="Missing better neighbor"):
        check_graph(graph, "en")


def test_wrong_persisted_score_fails(graph):
    graph.execute("UPDATE relations SET score_scaled=16777216*0.8 WHERE source=3")
    with pytest.raises(ValueError, match="Stale neighbor score"):
        check_graph(graph, "en")


def test_stale_score_outside_sample_is_also_rejected(graph):
    # The sampled search checks 16 evenly spaced sources, not all 104.
    for i in range(100):
        sid = f"x{i:02}"
        row = graph.execute("INSERT INTO senses VALUES(NULL,?,'en',?,?,'')", (sid, sid, sid))
        graph.execute(
            "INSERT INTO embeddings SELECT ?,vector FROM embeddings WHERE sense=1", (row.lastrowid,)
        )
        graph.execute("INSERT INTO relations VALUES(?,1,9,16777216)", (row.lastrowid,))
    graph.execute("UPDATE relations SET score_scaled=16777216*0.1 WHERE source=6")
    with pytest.raises(ValueError, match="Stale neighbor score for 6"):
        check_graph(graph, "en")
