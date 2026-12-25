import json
import sqlite3
from contextlib import closing
from io import BytesIO

import pytest

from lexicon import SCHEMA, english, japanese, japanese_forms, verb_forms
from neighbors import candidates


def test_irregular_participles_do_not_hide_regular_past_or_duplicate_particles():
    forms = {
        "die": {"dying"},
        "singe": {"singing"},
        "tie": {"tying"},
        "put": {"putting"},
        "take": {"took", "taken"},
        "take off": {"took off"},
    }
    assert set(verb_forms("die", forms)) == {"died", "dies", "dying"}
    assert set(verb_forms("singe", forms)) == {"singed", "singes", "singeing"}
    assert "tied up" in set(verb_forms("tie up", forms))
    assert set(verb_forms("put off", forms)) == {"putting off", "puts off"}
    assert set(verb_forms("take off", forms)) == {
        "took off",
        "taken off",
        "takes off",
        "taking off",
    }


def test_english_inflections_link_to_verbs_only_and_do_not_expand_embeddings():
    # The phrasal entry may precede the head verb in the source.
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        english(
            db,
            BytesIO(b"""
            <Lexicon>
              <LexicalEntry><Lemma writtenForm="take off" partOfSpeech="v"/>
                <Sense id="departure" synset="a"/></LexicalEntry>
              <LexicalEntry><Lemma writtenForm="take" partOfSpeech="n"/>
                <Sense id="shot" synset="b"/></LexicalEntry>
              <LexicalEntry><Lemma writtenForm="take" partOfSpeech="v"/>
                <Form writtenForm="took"/><Form writtenForm="taken"/>
                <Sense id="accept" synset="c"/></LexicalEntry>
              <Synset id="a"><Definition>depart</Definition></Synset>
              <Synset id="b"><Definition>shot</Definition></Synset>
              <Synset id="c"><Definition>accept</Definition></Synset>
            </Lexicon>"""),
        )
        assert db.execute("""
            SELECT f.lemma,s.gloss FROM forms f JOIN senses s ON f.sense=s.id
            WHERE f.lemma IN ('took','taking off','took off','taked off') ORDER BY f.lemma
        """).fetchall() == [
            ("taking off", "depart"),
            ("took", "accept"),
            ("took off", "depart"),
        ]
        assert candidates(db, "en", ["took"]) == []


@pytest.mark.parametrize(
    ("lemma", "tag", "expected", "wrong"),
    [
        ("急ぐ", "v5g", "急いで", "急いて"),
        ("行く", "v5k-s", "行った", "行いた"),
        ("予約", "vs", "予約しました", "予約したた"),
        ("間に合う", "v5u", "間に合わなかった", "間に合あなかった"),
        ("乗り換える", "v1", "乗り換えた", "乗り換えった"),
        ("帰る", "v5r", "帰った", "帰た"),
        ("取り消す", "v5s", "取り消して", "取り消いて"),
        ("来る", "vk", "来ました", "来りました"),
        ("くる", "vk", "こない", "くない"),
        ("早い", "adj-i", "早かった", "早いかった"),
    ],
)
def test_japanese_class_specific_forms(lemma, tag, expected, wrong):
    forms = set(japanese_forms(lemma, [tag]))
    assert expected in forms
    assert wrong not in forms


def test_japanese_reading_and_verb_restrictions_survive_lookup_expansion():
    def sense(gloss, reading, tags):
        return {
            "gloss": [{"text": gloss, "lang": "eng"}],
            "partOfSpeech": tags,
            "appliesToKana": [reading],
            "appliesToKanji": ["*"],
            "related": [],
            "antonym": [],
            "field": [],
            "misc": [],
        }

    word = {
        "id": "1",
        "kanji": [{"text": "人気", "common": True}],
        "kana": [{"text": k, "appliesToKanji": ["*"]} for k in ("にんき", "ひとけ")],
        "sense": [sense("popularity", "にんき", ["n"]), sense("presence", "ひとけ", ["n"])],
    }
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        japanese(db, BytesIO(json.dumps({"words": [word]}).encode()), {})
        assert db.execute("""
            SELECT f.lemma,s.gloss FROM forms f JOIN senses s ON f.sense=s.id
            WHERE f.ordinal=0 ORDER BY f.lemma
        """).fetchall() == [("にんき", "popularity"), ("ひとけ", "presence")]
