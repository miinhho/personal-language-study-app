import sqlite3
from contextlib import closing

import numpy as np
import pytest

from evaluation.graph import check_graph
from study_pipeline.lexicon import SCHEMA


@pytest.fixture(params=[0, 2])
def graph(request):
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        db.execute(f"PRAGMA user_version={request.param}")
        for sid, word, x, y in [
            ("a", "alpha", 1, 0),
            ("b", "beta", 0.8, 0.6),
            ("c", "gamma", 0.8, -0.6),
            ("d", "beta", 0.6, 0.8),
        ]:
            v = np.zeros(384, dtype="<f2" if request.param == 2 else "<f4")
            v[:2] = x, y
            db.execute("INSERT INTO senses VALUES(?,'en',?,?,'')", (sid, word, sid))
            db.execute("INSERT INTO embeddings VALUES(?,?)", (sid, v.tobytes()))
        db.executemany(
            "INSERT INTO relations VALUES(?,?,'embedding',?)",
            [("a", "b", 0.8), ("b", "a", 0.8), ("c", "a", 0.8), ("d", "a", 0.6)],
        )
        yield db


def test_cutoff_ties_and_self_spellings_are_allowed(graph):
    check_graph(graph, "en")
    graph.execute("UPDATE relations SET target='c' WHERE source='a'")
    check_graph(graph, "en")


def test_correct_score_for_weaker_sense_still_fails(graph):
    graph.execute("UPDATE relations SET target='d',score=0.6 WHERE source='a'")
    with pytest.raises(ValueError, match="Missing better neighbor"):
        check_graph(graph, "en")


def test_wrong_persisted_score_fails(graph):
    graph.execute("UPDATE relations SET score=0.1 WHERE source='c'")
    with pytest.raises(ValueError, match="Stale neighbor score"):
        check_graph(graph, "en")


def test_stale_score_outside_sample_is_also_rejected(graph):
    # The sampled search checks 16 evenly spaced sources, not all 104.
    for i in range(100):
        sid = f"x{i:02}"
        graph.execute("INSERT INTO senses VALUES(?,'en',?,?,'')", (sid, sid, sid))
        graph.execute(
            "INSERT INTO embeddings SELECT ?,vector FROM embeddings WHERE sense='a'", (sid,)
        )
        graph.execute("INSERT INTO relations VALUES(?,'a','embedding',1)", (sid,))
    graph.execute("UPDATE relations SET score=0.1 WHERE source='x01'")
    with pytest.raises(ValueError, match="Stale neighbor score for x01"):
        check_graph(graph, "en")
