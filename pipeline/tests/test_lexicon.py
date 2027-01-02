import json
import sqlite3
from contextlib import closing
from io import BytesIO

import pytest

from study_pipeline.english import english
from study_pipeline.japanese import japanese
from study_pipeline.lexicon import SCHEMA, SCORE_SCALE, add_relations, key


@pytest.fixture
def db():
    with closing(sqlite3.connect(":memory:")) as db:
        db.execute("PRAGMA foreign_keys=ON")
        db.executescript(SCHEMA)
        yield db


def test_different_meanings_do_not_inherit_synonyms(db):
    db.execute("INSERT INTO senses VALUES(17,'existing','ja','生','life','せい')")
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
    assert db.execute("""
        SELECT s.public_id,s.reading,k.name,r.score_scaled
        FROM senses s JOIN relations r ON r.target=s.id
        JOIN relation_kinds k ON k.id=r.kind
    """).fetchall() == [(key("ja", "1:2:life"), "せい", "related", 16777216)]


def test_native_relation_kinds_survive_reuse_duplicates_and_ties(db):
    db.executescript("""
        INSERT INTO senses VALUES
            (5,'src','en','start','begin',''),
            (9,'a','en','open','begin',''),
            (2,'b','en','launch','begin','');
        INSERT INTO relation_kinds VALUES(12,'synonym');
    """)
    add_relations(db, [(5, 2, "synonym"), (5, 9, "similar"), (5, 9, "synonym")])
    add_relations(db, [(5, 9, "similar")])
    assert db.execute("""
        SELECT s.public_id,k.name,r.score_scaled
        FROM relations r JOIN senses s ON s.id=r.target
        JOIN relation_kinds k ON k.id=r.kind
        WHERE r.source=5 ORDER BY r.score_scaled DESC,s.public_id,k.name LIMIT 2 OFFSET 1
    """).fetchall() == [("a", "synonym", 16777216), ("b", "synonym", 16777216)]


def test_score_storage_preserves_close_ranks_and_non_integral_scaled_values(db):
    scores = [0.9122999906539917, 0.9121999740600586, 0.1, -0.3]
    db.execute("INSERT INTO relation_kinds(name) VALUES ('embedding')")
    db.executemany(
        "INSERT INTO senses(public_id,lang,lemma,gloss,reading) VALUES(?,'en',?,'test','')",
        [(str(i), str(i)) for i in range(5)],
    )
    db.executemany(
        "INSERT INTO relations VALUES(1,?,1,?)",
        [(i, score * SCORE_SCALE) for i, score in enumerate(scores, 2)],
    )
    assert [
        s
        for (s,) in db.execute(
            "SELECT score_scaled/16777216.0 FROM relations ORDER BY score_scaled DESC"
        )
    ] == scores
    assert db.execute(
        "SELECT count(*) FROM relations WHERE typeof(score_scaled)='integer'"
    ).fetchone() == (2,)
