import json
import sqlite3
from contextlib import closing

import numpy as np
import pytest

from evaluation import check_lookup, cli
from study_pipeline.lexicon import SCHEMA

PAIRS = [("cold", "illness", "cough", "temperature", "ice")]


def test_partial_cue_is_rejected_before_reporting_ranks(tmp_path, monkeypatch):
    monkeypatch.setattr(check_lookup, "DATA", tmp_path)
    with closing(sqlite3.connect(tmp_path / "lexicon.sqlite")) as db:
        db.executescript("""
            CREATE TABLE senses(id TEXT PRIMARY KEY, lemma TEXT);
            CREATE TABLE embeddings(sense TEXT PRIMARY KEY);
            INSERT INTO senses VALUES ('a','cold'),('b','cold'),('c','cough'),('d','cough');
            INSERT INTO embeddings VALUES ('a'),('b'),('c');
        """)
    with pytest.raises(ValueError, match="Incomplete embeddings"):
        check_lookup.check(None, strict=True)


@pytest.fixture
def dictionary():
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        for sid, word, axis in [
            ("illness", "cold", 0),
            ("temperature", "cold", 1),
            ("aloof", "cold", 2),
            ("cough", "cough", 0),
            ("ice", "ice", 1),
        ]:
            db.execute("INSERT INTO senses VALUES(?,'en',?,?,'')", (sid, word, sid))
            vector = np.zeros(384, dtype="<f4")
            vector[axis] = 1
            db.execute("INSERT INTO embeddings VALUES(?,?)", (sid, vector.tobytes()))
        yield db


def fake_lookup(cue):
    order = ["illness", "temperature", "aloof"]
    if cue == "ice":
        order[0], order[1] = order[1], order[0]
    return {
        sid: {"lemma": "cold", "gloss": sid, "cueScore": int(i == 0)} for i, sid in enumerate(order)
    }


def test_complete_results_with_real_vector_scores(dictionary, monkeypatch):
    def lookup(binary, lang, term, cue=None, *, lexicon):
        assert lexicon == "chosen.sqlite"
        return fake_lookup(cue)

    monkeypatch.setattr(check_lookup, "lookup", lookup)
    check_lookup.evaluate(dictionary, None, "en", PAIRS, strict=True, lexicon="chosen.sqlite")


def test_half_precision_scores_use_normalized_vectors_before_comparing(dictionary, monkeypatch):
    dictionary.execute("PRAGMA user_version=2")
    for sid, blob in dictionary.execute("SELECT sense,vector FROM embeddings").fetchall():
        vector = np.frombuffer(blob, dtype="<f4").astype("<f2")
        if sid == "cough":
            vector[:2] = [0.8, 0.6]
        dictionary.execute("UPDATE embeddings SET vector=? WHERE sense=?", (vector.tobytes(), sid))

    def lookup(binary, lang, term, cue=None, *, lexicon):
        hits = fake_lookup(cue)
        if cue == "cough":
            # Exact binary16 values of 0.8 and 0.6, evaluated in double precision.
            x, y = 0.7998046875, 0.60009765625
            norm = (x * x + y * y) ** 0.5
            hits["illness"]["cueScore"] = x / norm
            hits["temperature"]["cueScore"] = y / norm
        return hits

    monkeypatch.setattr(check_lookup, "lookup", lookup)
    check_lookup.evaluate(dictionary, None, "en", PAIRS, strict=True, lexicon="chosen.sqlite")


@pytest.mark.parametrize(
    "defect,error",
    [
        ("missing-from-both", "Candidate mismatch"),
        ("bad-gloss", "Incorrect dictionary contents"),
        ("missing-score", "incorrect score"),
        ("fabricated-score", "incorrect score"),
        ("reordered-tie", "Unstable"),
    ],
)
def test_cli_cannot_supply_its_own_answer_key(dictionary, monkeypatch, defect, error):
    def lookup(binary, lang, term, cue=None, *, lexicon):
        hits = fake_lookup(cue)
        if defect == "missing-from-both":
            del hits["aloof"]
        elif defect == "bad-gloss":
            hits["aloof"]["gloss"] = "unrelated"
        elif cue and defect == "missing-score":
            del hits["aloof"]["cueScore"]
        elif cue and defect == "fabricated-score":
            hits["aloof"]["cueScore"] = -0.25
        elif cue and defect == "reordered-tie":
            first, second, third = hits
            hits = {k: hits[k] for k in (first, third, second)}
        return hits

    monkeypatch.setattr(check_lookup, "lookup", lookup)
    with pytest.raises(ValueError, match=error):
        check_lookup.evaluate(dictionary, None, "en", PAIRS, strict=True, lexicon="chosen.sqlite")


def test_strict_checks_the_reserved_split_independently(dictionary, monkeypatch, tmp_path):
    path = tmp_path / "dictionary.sqlite"
    dictionary.commit()
    with closing(sqlite3.connect(path)) as dest:
        dictionary.backup(dest)
    monkeypatch.setattr(check_lookup, "PAIRS", {"en": PAIRS})
    monkeypatch.setattr(
        check_lookup, "HELD_OUT", {"en": [("cold", "temperature", "cough", "illness", "ice")]}
    )
    monkeypatch.setattr(
        check_lookup, "lookup", lambda b, lang, term, cue=None, **kw: fake_lookup(cue)
    )
    with pytest.raises(ValueError, match="MRR"):
        check_lookup.check(None, strict=True, lexicon=path)


def test_surface_report_distinguishes_missing_and_spurious_links(monkeypatch):
    def stale(binary, lang, term, *, lexicon):
        if term == "開けたい":
            return {"wrong": {"lemma": "開く"}}
        return {}

    monkeypatch.setattr(check_lookup, "lookup", stale)
    with pytest.raises(ValueError) as failure:
        check_lookup.check_forms(None, "stale.sqlite")
    assert "missing: 開けたい -> 開ける" in str(failure.value)
    assert "spurious: 開けたい -> 開く" in str(failure.value)


def test_related_preserves_order_and_kind_across_pages(monkeypatch):
    items = [{"id": str(i), "relation": "embedding"} for i in range(50)]
    items.append({"id": "0", "relation": "synonym"})

    def page(args, timeout):
        assert args[5:7] == ["-related", "a"]
        offset = int(args[-1])
        return json.dumps(items[offset : offset + 50])

    monkeypatch.setattr(cli.subprocess, "check_output", page)
    assert list(cli.related("study", "en", "a", lexicon="lexicon")) == items
    items[-1]["relation"] = "embedding"
    with pytest.raises(ValueError, match="Duplicate relation"):
        list(cli.related("study", "en", "a", lexicon="lexicon"))


def test_candidate_reordering_cannot_hide_a_worse_target_rank():
    with pytest.raises(ValueError, match="Worse rank"):
        check_lookup.compare_rank(
            "en", "cold", "cough", "illness", fake_lookup("cough"), fake_lookup("ice")
        )


def test_baseline_catches_reordered_neighbors_even_when_mrr_improves(dictionary, monkeypatch):
    def lookup(binary, lang, term, cue=None, *, lexicon):
        return fake_lookup(cue)

    def related(*args, lexicon):
        neighbors = [{"id": "a"}, {"id": "b"}]
        return reversed(neighbors) if lexicon == "before" else neighbors

    monkeypatch.setattr(check_lookup, "lookup", lookup)
    monkeypatch.setattr(check_lookup, "related", related)
    with pytest.raises(ValueError, match="changed related results"):
        check_lookup.evaluate(
            dictionary, "study", "en", PAIRS, strict=True, lexicon="after", previous="before"
        )
