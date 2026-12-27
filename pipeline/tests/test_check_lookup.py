import sqlite3
from contextlib import closing

import pytest

from evaluation import check_lookup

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


def test_unscored_distractor_cannot_improve_rank(monkeypatch):
    hits = {
        "a": {"lemma": "cold", "gloss": "illness", "cueScore": 1},
        "b": {"lemma": "cold", "gloss": "temperature", "cueScore": 0},
        "c": {"lemma": "cold", "gloss": "aloof"},
    }
    monkeypatch.setattr(check_lookup, "lookup", lambda *_, **kwargs: hits)
    with pytest.raises(ValueError, match="Missing score"):
        check_lookup.evaluate(None, "en", PAIRS)


def test_strict_requires_better_ranking_across_all_senses(monkeypatch):
    hits = {
        k: {"lemma": "cold", "gloss": k, "cueScore": 1} for k in ("illness", "aloof", "temperature")
    }
    monkeypatch.setattr(check_lookup, "lookup", lambda *_, **kwargs: hits)
    check_lookup.evaluate(None, "en", PAIRS)
    with pytest.raises(ValueError, match="MRR"):
        check_lookup.evaluate(None, "en", PAIRS, strict=True)

    def reordered(binary, lang, term, cue=None, *, lexicon):
        if cue != "ice":
            return hits
        return {
            k: dict(item, cueScore=int(k == "temperature"))
            for k, item in sorted(hits.items(), key=lambda pair: pair[0] != "temperature")
        }

    monkeypatch.setattr(check_lookup, "lookup", reordered)
    check_lookup.evaluate(None, "en", PAIRS, strict=True)


def test_ambiguous_keyword_does_not_choose_first_hit(monkeypatch):
    hits = {k: {"lemma": "cold", "gloss": "illness"} for k in ("a", "b")}
    monkeypatch.setattr(check_lookup, "lookup", lambda *_, **kwargs: hits)
    with pytest.raises(ValueError, match="got 2"):
        check_lookup.evaluate(None, "en", PAIRS)


def test_tie_reordering_cannot_fake_a_gain(tmp_path, monkeypatch):
    lex = tmp_path / "chosen.sqlite"

    def tied(binary, lang, term, cue=None, *, lexicon):
        assert lexicon == lex
        hits = {k: {"lemma": term, "gloss": k, "cueScore": 1} for k in ("illness", "temperature")}
        return dict(reversed(hits.items())) if cue == "ice" else hits

    monkeypatch.setattr(check_lookup, "lookup", tied)
    with pytest.raises(ValueError, match="Unstable"):
        check_lookup.evaluate(None, "en", PAIRS, strict=True, lexicon=lex)
