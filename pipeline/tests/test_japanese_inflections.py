import json
import sqlite3
from contextlib import closing
from io import BytesIO

import pytest

from study_pipeline.japanese import japanese
from study_pipeline.lexicon import SCHEMA
from study_pipeline.morphology.japanese import conjugate, lookup_forms
from study_pipeline.sources import DATA, JAPANESE_MORPHOLOGY

pytestmark = pytest.mark.skipif(
    not all((DATA / name).exists() for name in JAPANESE_MORPHOLOGY),
    reason="Install the two pinned JMdictDB tables per pipeline/JAPANESE.md",
)


@pytest.mark.parametrize(
    ("lemma", "tag", "expected", "wrong"),
    [
        ("会う", "v5u", "会おう", "会よう"),
        ("食べる", "v1", "食べよう", "食べおう"),
        ("来る", "vk", "来よう", "来ろう"),
        ("くる", "vk", "こよう", "くよう"),
        ("予約", "vs", "予約しよう", "予約よう"),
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
        ("いい", "adj-ix", "よかった", "いかった"),
        ("良い", "adj-ix", "良くなかった", "よくなかった"),
        ("かっこいい", "adj-ix", "かっこよければ", "かっこいければ"),
        ("問う", "v5u-s", "問うた", "問った"),
        ("乞う", "v5u-s", "乞うて", "乞って"),
        ("くる", "vk", "こなければ", "くなければ"),
        ("行く", "v5k-s", "行きましょう", "行きましている"),
    ],
)
def test_japanese_class_specific_forms(lemma, tag, expected, wrong):
    forms = conjugate(lemma, [tag]).direct
    assert expected in forms
    assert wrong not in forms


@pytest.mark.parametrize(
    ("lemma", "tag", "expected", "excluded"),
    [
        (
            "ある",
            "v5r-i",
            {"あります", "ありません", "あった", "ない", "なかった"},
            {"あらない", "あっている"},
        ),
        ("有る", "v5r-i", {"有ります", "有った"}, {"有らない", "有っている"}),
        (
            "くださる",
            "v5aru",
            {"くださいます", "くださいました", "くださった"},
            {"くださります", "くださいたい"},
        ),
        ("おっしゃる", "v5aru", {"おっしゃいます", "おっしゃって"}, {"おっしゃります"}),
        ("なさる", "v5aru", {"なさいます", "なさった"}, {"なさります"}),
        ("食べる", "v1", {"食べたい", "食べている", "食べてる"}, {"食べりたい"}),
        ("泳ぐ", "v5g", {"泳ぎたい", "泳いでいる", "泳いでる"}, {"泳いている"}),
        ("行く", "v5k-s", {"行きたい", "行っている"}, {"行いている"}),
        ("予約", "vs", {"予約したい", "予約している"}, {"予約たい"}),
        ("来る", "vk", {"来たい", "来ている"}, {"来りたい"}),
        ("くる", "vk", {"きたい", "きている"}, {"くたい"}),
        ("いる", "v1", {"いたい"}, {"いている"}),
    ],
)
def test_japanese_common_constructions(lemma, tag, expected, excluded):
    forms = conjugate(lemma, [tag]).direct
    assert expected <= forms
    assert not excluded & forms


@pytest.mark.parametrize(
    ("lemma", "tag", "expected", "excluded"),
    [
        ("冷める", "v1", {"冷めたら", "冷めなかったら"}, {"冷めったら"}),
        ("泳ぐ", "v5g", {"泳いだら", "泳がなかったら"}, {"泳いたら"}),
        ("行く", "v5k-s", {"行ったら"}, {"行いたら"}),
        ("食べる", "v1", {"食べたら", "食べなかったら"}, {"食べったら"}),
        ("ある", "v5r-i", {"あったら", "なかったら"}, {"あらなかったら"}),
        ("来る", "vk", {"来たら", "来なかったら"}, {"来りたら"}),
        ("くる", "vk", {"きたら", "こなかったら"}, {"くたら"}),
        ("予約", "vs", {"予約したら", "予約しなかったら"}, {"予約たら"}),
        ("為る", "vs-i", set(), {"為たら"}),
        ("早い", "adj-i", {"早かったら", "早くなかったら"}, {"早いたら"}),
        ("会う", "v5u", {"会わなかったら"}, {"会わかったら"}),
        ("待つ", "v5t", {"待ったら"}, {"待ちまったら"}),
        ("冷める", "n", set(), {"冷めたら"}),
    ],
)
def test_japanese_conditionals_follow_confirmed_past(lemma, tag, expected, excluded):
    forms = conjugate(lemma, [tag]).direct
    assert expected <= forms
    assert not excluded & forms


@pytest.mark.parametrize(
    ("lemma", "tag", "expected", "wrong"),
    [
        ("会う", "v5u", "会えば", "会うれば"),
        ("急ぐ", "v5g", "急げば", "急ぎれば"),
        ("行く", "v5k-s", "行けば", "行きれば"),
        ("帰る", "v5r", "帰れば", "帰りれば"),
        ("乗り換える", "v1", "乗り換えれば", "乗り換えればば"),
        ("食べる", "v1-s", "食べれば", "食べるば"),
        ("予約", "vs", "予約すれば", "予約しれば"),
        ("来る", "vk", "来れば", "来ればば"),
        ("くる", "vk", "くれば", "きれば"),
        ("早い", "adj-i", "早ければ", "早いれば"),
        ("乗り換え", "n", "乗り換え", "乗り換えれば"),
    ],
)
def test_japanese_affirmative_conditionals_follow_part_of_speech(lemma, tag, expected, wrong):
    forms = conjugate(lemma, [tag]).direct
    if tag == "n":
        assert not forms
    else:
        assert expected in forms
    assert wrong not in forms


@pytest.mark.parametrize(
    ("lemma", "tag", "potential", "polite"),
    [
        ("貰う", "v5u", "貰える", "貰えます"),
        ("もらう", "v5u", "もらえる", "もらえます"),
        ("急ぐ", "v5g", "急げる", "急げます"),
        ("泳ぐ", "v5g", "泳げる", "泳げます"),
        ("読む", "v5m", "読める", "読めます"),
        ("行く", "v5k-s", "行ける", "行けます"),
        ("帰る", "v5r", "帰れる", "帰れます"),
        ("話す", "v5s", "話せる", "話せます"),
    ],
)
def test_regular_godan_potential_is_conjugated_as_ichidan(lemma, tag, potential, polite):
    forms = conjugate(lemma, [tag]).derived
    assert {potential, polite} <= forms
    assert polite + "か" not in forms
    stem = potential[:-1]
    assert not {stem + ending for ending in ("たい", "よう", "ましょう")} & forms
    assert {
        stem + ending
        for ending in ("た", "ない", "て", "ている", "たら", "れば", "なければ", "ませんでした")
    } <= forms


def test_volition_belongs_to_lexical_verbs_even_when_potential_spelling_coincides():
    direct, derived, _ = conjugate("開く", ["v5k"])
    assert {"開きたい", "開こう", "開きましょう"} <= direct
    assert "開ける" in derived
    independent = {"開けたい", "開けよう", "開けましょう"}
    assert not derived & independent
    assert independent <= conjugate("開ける", ["v1", "vt"]).direct


@pytest.mark.parametrize(
    ("lemma", "tag"),
    [("貰う", "n"), ("ある", "v5r-i"), ("くださる", "v5aru"), ("食べる", "v1"), ("予約", "vs")],
)
def test_potential_projection_does_not_guess_other_classes(lemma, tag):
    assert not conjugate(lemma, [tag]).derived


def test_progressive_is_excluded_only_for_the_auxiliary_itself():
    assert "居ている" not in lookup_forms([("居る", "いる")], ["v1"], {"v1", "aux-v"}).direct
    assert "射ている" in lookup_forms([("射る", "いる")], ["v1"], {"v1"}).direct
    assert "上げている" in lookup_forms([("上げる", "あげる")], ["v1"], {"v1", "aux-v"}).direct


@pytest.mark.parametrize("lemma", ["向いている", "間に合っている", "死んでいる", "食べている"])
def test_progressive_has_no_second_aspect_but_still_inflects(lemma):
    forms, _, _ = conjugate(lemma, ["exp", "v1"])
    stem = lemma[:-1]
    assert {stem + "た", stem + "ます", stem + "て"} <= forms
    assert not {stem + "ている", stem + "てる"} & forms


def test_contracted_progressive_uses_variant_evidence_not_bare_ending():
    forms, _, _ = lookup_forms(
        [("変わってる", "かわってる"), ("変わっている", "かわっている")], ["exp", "v1"], {"v1"}
    )
    assert "変わってた" in forms and "変わってている" not in forms
    variants = [("付いている", "ついている"), ("ツイてる", "ツイてる")]
    forms, _, _ = lookup_forms(variants, ["exp", "v1"], {"exp", "v1"})
    assert "ツイてた" in forms and "ツイてている" not in forms
    for lemma in ["悔いる", "用いる", "音を立てる", "家を出る"]:
        assert lemma[:-1] + "ている" in conjugate(lemma, ["v1"]).direct


def test_existential_spelling_and_godan_homophone_are_distinct():
    forms, _, _ = lookup_forms([("誰かが居る", "だれかがいる")], ["exp", "v1"], {"exp", "v1"})
    assert "誰かが居た" in forms and "誰かが居ている" not in forms
    assert "だれかがいている" not in forms
    forms, _, _ = lookup_forms([("気に入る", "きにいる")], ["exp", "v5r"], {"exp", "v5r"})
    assert {"気に入っている", "きにいっている"} <= forms


def test_adjectival_suffix_is_not_an_independent_regular_form_of_an_irregular_adjective():
    spellings = [("いい", "いい")]
    tags = {"adj-ix", "suf", "adj-i"}
    assert "よかった" in lookup_forms(spellings, ["adj-ix"], tags).direct
    assert not lookup_forms(spellings, ["suf", "adj-i"], tags).direct


def test_potential_alias_keeps_its_source_sense_and_lower_priority():
    def entry(word, tag, number):
        return {
            "id": str(number),
            "kanji": [],
            "kana": [{"text": word, "appliesToKanji": []}],
            "sense": [
                {
                    "gloss": [{"text": word, "lang": "eng"}],
                    "partOfSpeech": [tag],
                    "appliesToKana": ["*"],
                    "appliesToKanji": ["*"],
                    "related": [],
                    "antonym": [],
                    "field": [],
                    "misc": [],
                }
            ],
        }

    words = [entry("もらう", "v5u", 1), entry("もらえる", "v1", 2)]
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        japanese(db, BytesIO(json.dumps({"words": words}).encode()), {})
        assert set(
            db.execute("""
            SELECT s.lemma,f.ordinal FROM forms f JOIN senses s ON s.id=f.sense
            WHERE f.lemma='もらえます'
        """)
        ) == {("もらう", -1), ("もらえる", 0)}
        assert set(
            db.execute("""
            SELECT s.lemma,f.ordinal FROM forms f JOIN senses s ON s.id=f.sense
            WHERE f.lemma='もらえる'
        """)
        ) == {("もらう", -1), ("もらえる", 1)}


def test_japanese_constructions_are_linked_to_the_original_sense():
    words = []
    for word, tag in (
        ("ある", "v5r-i"),
        ("くださる", "v5aru"),
        ("食べる", "v1"),
        ("さます", "v5s"),
    ):
        words.append(
            {
                "id": str(len(words) + 1),
                "kanji": [],
                "kana": [{"text": word, "appliesToKanji": []}],
                "sense": [
                    {
                        "gloss": [{"text": word, "lang": "eng"}],
                        "partOfSpeech": [tag],
                        "appliesToKana": ["*"],
                        "appliesToKanji": ["*"],
                        "related": [],
                        "antonym": [],
                        "field": [],
                        "misc": [],
                    }
                ],
            }
        )
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        japanese(db, BytesIO(json.dumps({"words": words}).encode()), {})
        assert set(
            db.execute("""
            SELECT f.lemma, s.lemma FROM forms f JOIN senses s ON s.id=f.sense
            WHERE f.ordinal=-2
        """)
        ) == {("あり", "ある"), ("くださり", "くださる"), ("食べ", "食べる"), ("さまし", "さます")}
        assert set(
            db.execute("""
            SELECT f.lemma,s.lemma FROM forms f JOIN senses s ON s.id=f.sense
            WHERE f.lemma IN ('ありません','くださいます','食べたい','食べている','くださります',
                              'あれば','くだされば','食べれば')
        """)
        ) == {
            ("ありません", "ある"),
            ("くださいます", "くださる"),
            ("食べたい", "食べる"),
            ("食べている", "食べる"),
            ("あれば", "ある"),
            ("くだされば", "くださる"),
            ("食べれば", "食べる"),
        }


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


def test_same_written_inflection_preserves_distinct_spoken_forms():
    enter = lookup_forms([("入る", "はいる")], {"v5r"}, {"v5r"})
    put_in = lookup_forms([("入れる", "いれる")], {"v1"}, {"v1"})
    assert {"入れない", "はいれない"} <= enter.derived
    assert {"入れない", "いれない"} <= put_in.direct
    assert "いれない" not in enter.derived
    assert "はいれない" not in put_in.direct
    assert "入れ" in put_in.stems
    assert "入れ" not in enter.derived
