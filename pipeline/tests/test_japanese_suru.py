import json
import sqlite3
from contextlib import closing
from io import BytesIO

import pytest

from study_pipeline.japanese import japanese
from study_pipeline.lexicon import SCHEMA
from study_pipeline.morphology.japanese import conjugate
from study_pipeline.sources import DATA, JAPANESE_MORPHOLOGY

pytestmark = pytest.mark.skipif(
    not all((DATA / name).exists() for name in JAPANESE_MORPHOLOGY),
    reason="Install the two pinned JMdictDB tables per pipeline/JAPANESE.md",
)


@pytest.mark.parametrize("word", ["愛する", "要する", "あいする"])
def test_special_suru_verbs_keep_shared_forms_without_guessing_negatives(word):
    stem = word[:-2]
    forms = conjugate(word, ["vs-s"]).direct
    assert {
        stem + ending
        for ending in (
            "しよう",
            "して",
            "した",
            "します",
            "しました",
            "しません",
            "したい",
            "している",
            "してる",
        )
    } <= forms
    assert stem + "しない" not in forms
    assert word + "する" not in forms


def test_ordinary_suru_and_traditional_spelling():
    assert {"した", "して", "しない", "します"} <= conjugate("する", ["vs-i"]).direct
    assert {"予約した", "予約しない", "予約します"} <= conjugate("予約する", ["vs-i"]).direct
    assert {"為ます", "為ました", "為ません", "為ませんでした"} == conjugate(
        "為る", ["vs-i"]
    ).direct


def test_special_suru_forms_keep_the_original_sense():
    sense = {
        "gloss": [{"text": "to love", "lang": "eng"}],
        "partOfSpeech": ["vs-s", "vt"],
        "appliesToKana": ["*"],
        "appliesToKanji": ["*"],
        "related": [],
        "antonym": [],
        "field": [],
        "misc": [],
    }
    word = {
        "id": "1",
        "kanji": [{"text": "愛する", "common": True}],
        "kana": [{"text": "あいする", "appliesToKanji": ["*"]}],
        "sense": [sense],
    }
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        japanese(db, BytesIO(json.dumps({"words": [word]}).encode()), {})
        assert set(
            db.execute("""SELECT f.lemma,s.lemma,s.gloss FROM forms f
            JOIN senses s ON s.id=f.sense WHERE f.lemma IN ('愛した','あいして','愛しない')""")
        ) == {
            ("愛した", "愛する", "to love"),
            ("あいして", "愛する", "to love"),
        }
