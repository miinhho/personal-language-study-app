import json
import sqlite3
from contextlib import closing
from io import BytesIO

import pytest

from study_pipeline.english import english, noun_aliases, verb_aliases, verb_forms
from study_pipeline.japanese import japanese, japanese_forms, japanese_potentials
from study_pipeline.lexicon import SCHEMA


def test_plural_aliases_respect_dictionary_forms_and_skip_existing_plurals():
    nouns = {
        word: [word]
        for word in (
            "ticket box city boy bus child woman mouse men man sheep news species "
            "Paris London luggage trains train station stomach monarch epoch church quiz"
        ).split()
    }
    irregular = {"bus": {"busses"}, "child": {"children"}, "man": {"men"}, "mouse": {"mice"}}
    assert set(noun_aliases(nouns, irregular)) == {
        ("tickets", "ticket"),
        ("boxes", "box"),
        ("cities", "city"),
        ("boys", "boy"),
        ("buses", "bus"),
        ("busses", "bus"),
        ("children", "child"),
        ("women", "woman"),
        ("mice", "mouse"),
        ("men", "man"),
        ("trains", "train"),
        ("stations", "station"),
        ("stomachs", "stomach"),
        ("monarchs", "monarch"),
        ("epochs", "epoch"),
        ("churches", "church"),
        ("quizzes", "quiz"),
    }


def test_plural_lookup_includes_rail_sense_and_keeps_noun_forms_off_verbs():
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        english(
            db,
            BytesIO(b"""
            <Lexicon>
              <LexicalEntry><Lemma writtenForm="train" partOfSpeech="n"/>
                <Sense id="rail" synset="a"/><Sense id="trail" synset="b"/></LexicalEntry>
              <LexicalEntry><Lemma writtenForm="train" partOfSpeech="v"/>
                <Sense id="teach" synset="c"/></LexicalEntry>
              <LexicalEntry><Lemma writtenForm="mouse" partOfSpeech="n"/>
                <Form writtenForm="mice"/><Sense id="animal" synset="d"/></LexicalEntry>
              <LexicalEntry><Lemma writtenForm="mouse" partOfSpeech="v"/>
                <Sense id="hunt" synset="e"/></LexicalEntry>
              <Synset id="a"><Definition>rail</Definition></Synset>
              <Synset id="b"><Definition>trail</Definition></Synset>
              <Synset id="c"><Definition>teach</Definition></Synset>
              <Synset id="d"><Definition>animal</Definition></Synset>
              <Synset id="e"><Definition>hunt</Definition></Synset>
            </Lexicon>"""),
        )
        assert set(
            db.execute("""
            SELECT f.lemma,s.gloss FROM forms f JOIN senses s ON f.sense=s.id
            WHERE f.ordinal=0 AND f.lemma IN ('trains','mice','mouses')
        """)
        ) == {
            ("trains", "rail"),
            ("trains", "trail"),
            ("trains", "teach"),
            ("mice", "animal"),
            ("mouses", "hunt"),
        }


@pytest.mark.parametrize(
    ("lemma", "source", "regular", "irregular", "shared"),
    [
        ("lie", "oewn-lie__2.32.00..", "lied", {"lay", "lain"}, "lying"),
        ("hang", "oewn-hang__2.41.00..", "hanged", {"hung"}, "hanging"),
        ("ring", "oewn-ring__2.35.03..", "ringed", {"rang", "rung"}, "ringing"),
        ("shine", "oewn-shine__2.35.00..", "shined", {"shone"}, "shining"),
        ("fly", "oewn-fly__2.35.01..", "flied", {"flew", "flown"}, "flying"),
    ],
)
def test_past_tense_tracks_sense_without_splitting_present(
    lemma, source, regular, irregular, shared
):
    verbs = {lemma: [(source, "a"), ("other", "b")]}
    aliases = set(verb_aliases(verbs, {lemma: irregular | {shared}}))
    assert (regular, "a") in aliases and (regular, "b") not in aliases
    for form in irregular:
        assert (form, "a") not in aliases and (form, "b") in aliases
    assert (shared, "a") in aliases and (shared, "b") in aliases


def test_irregular_participles_do_not_hide_regular_past_or_duplicate_particles():
    forms = {
        "be": {"is", "was", "been"},
        "travel": {"travelled", "travelling"},
        "die": {"dying"},
        "singe": {"singing"},
        "tie": {"tying"},
        "put": {"putting"},
        "take": {"took", "taken"},
        "take off": {"took off"},
    }
    assert set(verb_forms("be", forms)) == {"is", "was", "been", "being"}
    assert {"traveling", "travelling", "traveled", "travelled"} <= set(verb_forms("travel", forms))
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


def test_english_inflections_link_to_verbs_only():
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
    ],
)
def test_japanese_class_specific_forms(lemma, tag, expected, wrong):
    forms = set(japanese_forms(lemma, [tag]))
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
    forms = set(japanese_forms(lemma, [tag]))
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
        ("冷める", "n", set(), {"冷めたら"}),
    ],
)
def test_japanese_conditionals_follow_confirmed_past(lemma, tag, expected, excluded):
    forms = set(japanese_forms(lemma, [tag]))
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
    forms = set(japanese_forms(lemma, [tag]))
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
        ("行く", "v5k-s", "行ける", "行けます"),
        ("帰る", "v5r", "帰れる", "帰れます"),
        ("話す", "v5s", "話せる", "話せます"),
    ],
)
def test_regular_godan_potential_is_conjugated_as_ichidan(lemma, tag, potential, polite):
    forms = set(japanese_potentials(lemma, [tag]))
    assert {potential, polite} <= forms
    assert polite + "か" not in forms


@pytest.mark.parametrize(
    ("lemma", "tag"),
    [("貰う", "n"), ("ある", "v5r-i"), ("くださる", "v5aru"), ("食べる", "v1"), ("予約", "vs")],
)
def test_potential_projection_does_not_guess_other_classes(lemma, tag):
    assert not list(japanese_potentials(lemma, [tag]))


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
    for word, tag in (("ある", "v5r-i"), ("くださる", "v5aru"), ("食べる", "v1")):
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


def test_american_cancel_forms_and_quiz_doubling():
    assert {"cancelled", "canceled", "cancelling", "canceling"} <= set(
        verb_forms("cancel", {"cancel": {"cancelled", "cancelling"}})
    )
    forms = set(verb_forms("quiz", {"quiz": {"quizzed", "quizzing"}}))
    assert "quizzes" in forms and "quizes" not in forms


@pytest.mark.parametrize(
    ("lemma", "correct", "wrong"),
    [("stomach", "stomachs", "stomaches"), ("watch", "watches", "watchs")],
)
def test_noun_and_verb_agree_on_final_ch(lemma, correct, wrong):
    assert set(noun_aliases({lemma: [lemma]}, {})) == {(correct, lemma)}
    forms = set(verb_forms(lemma, {}))
    assert correct in forms and wrong not in forms
