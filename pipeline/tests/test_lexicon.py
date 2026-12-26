import json
import sqlite3
from contextlib import closing
from io import BytesIO

import pytest

from study_pipeline import sources
from study_pipeline.english import english
from study_pipeline.japanese import japanese
from study_pipeline.lexicon import SCHEMA


@pytest.fixture
def db():
    with closing(sqlite3.connect(":memory:")) as db:
        db.execute("PRAGMA foreign_keys=ON")
        db.executescript(SCHEMA)
        yield db


def test_different_meanings_do_not_inherit_synonyms(db):
    english(
        db,
        BytesIO(b"""
    <Lexicon>
      <LexicalEntry><Lemma writtenForm="light"/>
        <Sense id="a" synset="one"/><Sense id="b" synset="two"/>
      </LexicalEntry>
      <LexicalEntry><Lemma writtenForm="pale"/><Sense id="c" synset="one"/></LexicalEntry>
      <Synset id="one" lexfile="adj.all"><Definition>low saturation</Definition>
        <Example>pale green</Example></Synset>
      <Synset id="two"><Definition>little weight</Definition></Synset>
    </Lexicon>"""),
    )
    assert db.execute("SELECT count(*) FROM senses WHERE lemma='light'").fetchone() == (2,)
    assert (
        db.execute("""SELECT gloss,part_of_speech,synset_example
        FROM usage_hints JOIN senses ON sense=id WHERE lemma='light' ORDER BY gloss""").fetchall()
        == [("little weight", "", ""), ("low saturation", "adj", "pale green")]
    )
    assert db.execute("""SELECT s.gloss,t.lemma FROM senses s JOIN relations r ON s.id=r.source
        JOIN senses t ON t.id=r.target WHERE s.lemma='light'""").fetchall() == [
        ("low saturation", "pale")
    ]


def sense(gloss, reading="*", **attrs):
    return {
        "gloss": [{"text": gloss, "lang": "eng"}],
        "appliesToKana": [reading],
        "appliesToKanji": ["*"],
        "related": [],
        "antonym": [],
        "field": [],
        "misc": [],
        **attrs,
    }


def test_restrictions_and_unambiguous_cross_references(db):
    words = [
        {
            "id": "1",
            "kanji": [{"text": "生", "common": True}],
            "kana": [{"text": k, "appliesToKanji": ["*"]} for k in ("なま", "せい")],
            "sense": [sense("raw", "なま"), sense("life", "せい")],
        },
        {
            "id": "2",
            "kanji": [],
            "kana": [{"text": "いのち", "appliesToKanji": ["*"]}],
            "sense": [sense("life", related=[["生"], ["生", "せい", 2]])],
        },
        {
            "id": "3",
            "kanji": [{"text": "珈琲", "common": False}],
            "kana": [{"text": "コーヒー", "appliesToKanji": ["*"]}],
            "sense": [sense("coffee", misc=["uk"], field=["food"])],
        },
    ]
    japanese(db, BytesIO(json.dumps({"words": words}).encode()), {"food": "food"})
    assert db.execute("SELECT lemma,gloss FROM senses WHERE reading='コーヒー'").fetchone() == (
        "コーヒー",
        "[food] coffee",
    )
    assert db.execute("SELECT count(*) FROM forms WHERE lemma='生'").fetchone() == (2,)
    assert db.execute("""SELECT register_note FROM usage_hints JOIN senses ON sense=id
        WHERE reading='コーヒー'""").fetchone() == ("uk, food",)
    assert db.execute("SELECT reading FROM senses JOIN relations ON target=id").fetchall() == [
        ("せい",)
    ]


def test_untrusted_download_never_replaces_input(monkeypatch, tmp_path):
    monkeypatch.setattr(sources, "DATA", tmp_path)
    monkeypatch.setattr(sources, "urlopen", lambda url, timeout: BytesIO(b"damaged"))
    with pytest.raises(ValueError, match="SHA256"):
        sources.prepare({"dict": ("https://example.com/", "abc")})
    assert not list(tmp_path.iterdir())
