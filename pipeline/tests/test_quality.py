import sqlite3
from contextlib import closing
from math import sqrt

import numpy as np
import pytest

from evaluation.contrasts import HELD_OUT, PAIRS
from evaluation.quality import check, contrast, evaluate, ranks
from study_pipeline.lexicon import SCHEMA
from study_pipeline.validation import check_neighbors, stored_matrix


def vector(x, y):
    embedding = np.zeros(384, dtype="<f2")
    embedding[:2] = x, y
    return embedding.tobytes()


@pytest.fixture
def db():
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        db.execute("INSERT INTO relation_kinds VALUES(9,'embedding')")
        for sid, term, gloss, x, y in [
            ("a", "cold", "illness", 1, 0),
            ("b", "cold", "temperature", 0, 1),
            ("c", "cough", "noun", 0.8, 0.6),
            ("d", "cough", "verb", 0.6, 0.8),
            ("e", "frost", "ice", 0, 1),
            ("f", "sneeze", "noun", 1, 0),
            ("g", "sneeze", "verb", sqrt(0.96), 0.2),
        ]:
            row = db.execute("INSERT INTO senses VALUES(NULL,?,'en',?,?,'')", (sid, term, gloss))
            db.execute("INSERT INTO embeddings VALUES(?,?)", (row.lastrowid, vector(x, y)))
        yield db


def test_rank_uses_the_best_sense_per_other_spelling(db):
    x, y = 0.7998046875, 0.60009765625  # 0.8 and 0.6 rounded to binary16
    cosine = x / sqrt(x * x + y * y)
    db.executemany(
        "INSERT INTO relations VALUES(?,?,9,16777216*?)", [(1, 3, cosine), (2, 4, cosine)]
    )
    queries, scores, hit = contrast(db, "en", "cold", "cough", "illness", "temperature")
    assert not hit  # both senses tie
    np.testing.assert_allclose(scores, cosine, atol=1e-6)
    # Two senses of sneeze outrank cough for a. Frost outranks it for b.
    np.testing.assert_array_equal(
        ranks(db, "en", ["cold"] * 2, ["cough"] * 2, queries, scores), [2, 2]
    )
    db.execute("DELETE FROM embeddings WHERE sense=4")
    with pytest.raises(ValueError, match="Missing en cue"):
        contrast(db, "en", "cold", "cough", "illness", "temperature")


def test_report_distinguishes_cosine_winners_from_truncated_edges(db, capsys):
    db.execute("INSERT INTO relations VALUES(2,5,9,16777216*1)")
    evaluate(db, "en", [("cold", "illness", "sneeze", "temperature", "frost")])
    report = capsys.readouterr().out
    assert "raw cosine contrasts 2 of 2" in report
    assert "stored contrasts 1 of 2" in report
    assert "@3 cue recall 2 contrasts 2 of 2" in report


def test_missing_and_stale_evidence_fails_loudly(db):
    with pytest.raises(ValueError, match="Incomplete"):
        check_neighbors(db)
    with pytest.raises(ValueError, match="Missing"):
        contrast(db, "en", "cold", "unknown", "illness", "temperature")
    with pytest.raises(ValueError, match="got 2"):
        contrast(db, "en", "cold", "frost", "", "temperature")
    with pytest.raises(ValueError, match="baseline"):
        evaluate(db, "en", [("cold", "illness", "cough", "temperature", "frost")])
    db.execute("INSERT INTO relations VALUES(2,5,9,16777216*0.7)")
    with pytest.raises(ValueError, match="Stale"):
        contrast(db, "en", "cold", "frost", "illness", "temperature")


@pytest.mark.parametrize("blob", [b"", vector(0, 0), vector(float("nan"), 1)])
def test_invalid_embedding_cannot_boost_a_score(blob):
    with pytest.raises(ValueError):
        stored_matrix([blob])


def test_neighbor_must_have_its_own_embedding(db):
    db.execute("INSERT INTO senses VALUES(8,'missing','en','absent','unused','')")
    db.execute("INSERT INTO relations SELECT sense,8,9,16777216*0.9 FROM embeddings")
    with pytest.raises(ValueError, match="Incomplete"):
        check_neighbors(db)


def test_uniformly_truncated_graph_cannot_replace_a_full_build(db):
    db.execute("""INSERT INTO relations
        SELECT sense, CASE WHEN sense=1 OR sense=2 THEN 3 ELSE 1 END,
               9,16777216*0.9 FROM embeddings""")
    check_neighbors(db, 1)
    with pytest.raises(ValueError, match="Unexpected en neighbor count"):
        check(db)


def test_contrasts_cover_distinct_words_and_cues_in_each_language():
    assert set(PAIRS) == set(HELD_OUT) == {"en", "ja"}
    for lang, reference in PAIRS.items():
        assert len(reference) == 12 and len(HELD_OUT[lang]) == 6
        pairs = reference + HELD_OUT[lang]
        assert len(pairs) == len({pair[0] for pair in pairs})
        assert not {x for a, _, b, _, c in reference for x in (a, b, c)}.intersection(
            x for a, _, b, _, c in HELD_OUT[lang] for x in (a, b, c)
        )
        for term, first, left, second, right in pairs:
            assert len({term, left, right}) == 3
            assert first != second
