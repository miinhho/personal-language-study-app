import sqlite3
from contextlib import closing

import pytest

import build_dictionary
import lexicon


def test_only_publish_after_validation(tmp_path, monkeypatch):
    destination = tmp_path / "lexicon.sqlite"
    destination.write_bytes(b"previous")
    vocabulary = tmp_path / "words.txt"

    def build(path):
        with closing(sqlite3.connect(path)) as db, db:
            db.executescript(lexicon.SCHEMA)
            db.execute("INSERT INTO senses VALUES ('a','en','train','sample','')")

    def verify(db, expected_k):
        assert expected_k == build_dictionary.neighbors.DEFAULT_K
        assert db.execute("SELECT count(*) FROM senses").fetchone() == (1,)
        raise ValueError("contrast regression")

    monkeypatch.setattr(build_dictionary.lexicon, "build", build)
    monkeypatch.setattr(build_dictionary.neighbors, "Encoder", object)
    monkeypatch.setattr(build_dictionary.neighbors, "enrich", lambda *args: None)
    monkeypatch.setattr(build_dictionary.quality, "check", verify)
    for term, error in [("unknown", "Missing vocabulary"), ("train", "contrast regression")]:
        vocabulary.write_text(term, encoding="utf-8")
        with pytest.raises(ValueError, match=error):
            build_dictionary.rebuild(destination, vocabulary)
        assert destination.read_bytes() == b"previous"
    monkeypatch.setattr(build_dictionary.quality, "check", lambda db, k: None)
    build_dictionary.rebuild(destination, vocabulary)
    with closing(sqlite3.connect(destination)) as db:
        assert db.execute("SELECT lemma FROM senses").fetchall() == [("train",)]
