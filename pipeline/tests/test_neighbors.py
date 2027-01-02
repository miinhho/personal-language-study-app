import sqlite3
from contextlib import closing

import numpy as np
import pytest

from study_pipeline.lexicon import SCHEMA
from study_pipeline.neighbors import edges
from study_pipeline.validation import check_neighbors


def test_cosine_neighbors_ignore_self_and_duplicated_spellings():
    rows = [("1", "same", "a"), ("2", "same", "b"), ("3", "next", "c"), ("4", "last", "d")]
    vectors = np.array([[1, 0], [1, 0], [0.8, 0.6], [0, 1]], dtype=np.float32)
    found = list(edges(rows, vectors, 2))
    assert [(src, dst) for src, dst, _ in found[:2]] == [("1", "3"), ("1", "4")]
    assert found[0][2] == pytest.approx(0.8)
    assert len(found) == 8


def test_polysemy_cannot_exhaust_the_candidate_window():
    rows = [(str(i), "run", "") for i in range(25)] + [("a", "move", ""), ("b", "walk", "")]
    vectors = np.array([[1, 0]] * 25 + [[0.8, 0.6], [0, 1]], dtype=np.float32)
    first = [(dst, score) for src, dst, score in edges(rows, vectors, 2) if src == "0"]
    assert [dst for dst, _ in first] == ["a", "b"]


def test_adaptive_search_matches_exhaustive_distinct_spelling_ranking():
    rng = np.random.default_rng(218)
    rows = [(str(i), "run" if i < 61 else str(i), "") for i in range(319)]
    vectors = rng.normal(size=(len(rows), 384)).astype(np.float32)
    vectors[:61, 0] += 50
    vectors /= np.linalg.norm(vectors, axis=1, keepdims=True)
    result = {}
    for src, dst, _ in edges(rows, vectors, 5):
        result.setdefault(src, []).append(dst)
    for i, scores in enumerate(vectors @ vectors.T):
        distinct = {}
        for j in np.argsort(-scores):
            if rows[j][1] != rows[i][1]:
                distinct.setdefault(rows[j][1], str(j))
        assert result[str(i)] == list(distinct.values())[:5]


def test_search_stops_when_fewer_distinct_lemmas_than_k_exist():
    rows = [("1", "same", ""), ("2", "same", ""), ("3", "other", "")]
    result = list(edges(rows, np.eye(3, dtype=np.float32), 10))
    assert len(result) == 3
    assert all((src == "3") != (dst == "3") for src, dst, _ in result)


def test_quality_detects_an_embedding_missing_all_neighbors():
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        db.executescript("""
            INSERT INTO senses VALUES (1,'a','en','first','first',''), (2,'b','en','next','next','');
            INSERT INTO embeddings VALUES(1,zeroblob(768)),(2,zeroblob(768));
            INSERT INTO relation_kinds VALUES(1,'embedding');
            INSERT INTO relations VALUES(1,2,1,13000000);
        """)
        with pytest.raises(ValueError, match="Incomplete"):
            check_neighbors(db)
        db.execute("INSERT INTO relations VALUES(2,1,1,13000000)")
        check_neighbors(db)
