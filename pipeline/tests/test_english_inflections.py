import sqlite3
from contextlib import closing
from io import BytesIO

import pytest

from study_pipeline.english import english
from study_pipeline.lexicon import SCHEMA, key
from study_pipeline.morphology.english import EnglishMorphology
from study_pipeline.morphology.scowl import read_scowl
from study_pipeline.sources import DATA, ENGLISH_MORPHOLOGY, verify


def test_plural_aliases_respect_dictionary_forms_and_skip_existing_plurals():
    nouns = {
        word: [word]
        for word in (
            "ticket box city boy bus child woman mouse men man sheep news species "
            "Paris London luggage trains train station stomach monarch epoch church quiz"
        ).split()
    }
    irregular = {"bus": {"busses"}, "child": {"children"}, "man": {"men"}, "mouse": {"mice"}}
    morph = EnglishMorphology([], {(word, "n"): forms for word, forms in irregular.items()})
    assert {(form, word) for word in nouns for form in morph.forms(word, "n")} == {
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


def test_example_plurals_survive_competing_labels_only_for_their_own_sense():
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        english(
            db,
            BytesIO(b"""
            <Lexicon>
              <LexicalEntry><Lemma writtenForm="tire" partOfSpeech="n"/>
                <Sense id="wheel" synset="a"/></LexicalEntry>
              <LexicalEntry><Lemma writtenForm="brother" partOfSpeech="n"/>
                <Sense id="member" synset="b"/><Sense id="relative" synset="c"/>
                <Sense id="monk" synset="d"/></LexicalEntry>
              <Synset id="a"><Definition>hoop that covers a wheel</Definition>
                <Example>Automobile tires are filled with air.</Example></Synset>
              <Synset id="b"><Definition>a member of a religious group</Definition>
                <Example>They met weekly.</Example><Example>His brothers helped.</Example></Synset>
              <Synset id="c"><Definition>a sibling</Definition>
                <Example>Her brother came home.</Example></Synset>
              <Synset id="d"><Definition>a religious title</Definition>
                <Example>The brethren arrived.</Example></Synset>
            </Lexicon>"""),
            [
                "35: tire <n> {exhausted}: tires",
                "",
                "35: tire <n> {wheel}",
                "",
                "35: brother <n>: brothers",
                "",
                "35: brother <n> {religious}: brethren",
            ],
        )
        assert set(
            db.execute("SELECT f.lemma,s.public_id FROM forms f JOIN senses s ON s.id=f.sense")
        ) == {
            ("tires", key("en", "wheel")),
            ("brothers", key("en", "member")),
            ("brothers", key("en", "relative")),
            ("brethren", key("en", "monk")),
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
            ["35: mouse <v>: moused, mousing, mouses"],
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
    ("lemma", "label", "context", "regular", "irregular", "shared"),
    [
        ("lie", "fib", "She lied.", "lied", {"lay", "lain"}, "lying"),
        ("hang", "execute", "execute", "hanged", {"hung"}, "hanging"),
        ("ring", "encircle", "encircle", "ringed", {"rang", "rung"}, "ringing"),
        ("shine", "polish", "polish", "shined", {"shone"}, "shining"),
        ("fly", "baseball", "baseball", "flied", {"flew", "flown"}, "flying"),
    ],
)
def test_context_picks_the_supported_paradigm(lemma, label, context, regular, irregular, shared):
    rows = [
        f"35: {lemma} <v> {{{label}}}",
        f"35: - <v> {{{label}}}: {regular}, {shared}, -",
        "",
        f"35: {lemma} <v> {{other}}: {', '.join(sorted(irregular))}, {shared}, -",
    ]
    m = EnglishMorphology(rows, {(lemma, "v"): irregular})
    assert m.forms(lemma, "v", context) == {regular, shared}
    assert m.forms(lemma, "v", "other") == irregular | {shared}
    assert m.forms(lemma, "v", context + " other") == {shared}


def test_dictionary_covers_full_paradigms_and_phrasal_verbs():
    aliases = EnglishMorphology([], {("singe", "v"): {"singing"}, ("take off", "v"): {"took off"}})
    assert aliases.forms("be", "v") == {"is", "was", "been", "being", "were", "am", "are"}
    assert {"traveling", "travelling", "traveled", "travelled"} <= aliases.forms("travel", "v")
    assert aliases.forms("die", "v") == {"died", "dies", "dying"}
    assert aliases.forms("singe", "v") == {"singed", "singes", "singeing"}
    assert "tied up" in aliases.forms("tie up", "v")
    assert aliases.forms("put off", "v") == {"putting off", "puts off"}
    assert aliases.forms("take off", "v") == {"took off", "taken off", "takes off", "taking off"}
    assert aliases.forms("better", "a") == set()
    assert aliases.forms("good", "a") == {"better", "best"}
    assert aliases.forms("fast", "r") == {"faster", "fastest"}
    assert aliases.forms("nonsensicalword", "n") == set()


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


def test_alternates_and_doubling_come_from_dictionary_entries():
    aliases = EnglishMorphology([], {})
    assert {"cancelled", "canceled", "cancelling", "canceling"} <= aliases.forms("cancel", "v")
    assert "quizzes" in aliases.forms("quiz", "v")
    assert "quizes" not in aliases.forms("quiz", "v")


@pytest.mark.parametrize(
    ("lemma", "correct", "wrong"),
    [("stomach", "stomachs", "stomaches"), ("watch", "watches", "watchs")],
)
def test_noun_and_verb_agree_on_final_ch(lemma, correct, wrong):
    aliases = EnglishMorphology([], {})
    assert aliases.forms(lemma, "n") == {correct}
    forms = aliases.forms(lemma, "v")
    assert correct in forms and wrong not in forms


def test_default_paradigm_beats_lemma_wide_exception_without_matching_context():
    morph = EnglishMorphology(
        ["35: brother <n>: brothers", "", "35: brother <n> {religious}: brethren"],
        {("brother", "n"): {"brethren"}},
    )
    assert morph.forms("brother", "n", "a male sibling") == {"brothers"}
    assert morph.forms("brother", "n", "a member of a religious order") == {"brethren"}


def test_scowl_notes_cannot_replace_forms_or_split_their_group():
    rows = [
        "35: offer <v> # report: offeredwrong, offerswrong",
        "## Notes about this spelling family",
        "35: - <v>: offered, offering, offers # fixme: offerred, offerring: check if variant",
        "",
        "40: color <n>: (colors | ~: colours) #! unmarked variants: junk, bogus",
    ]
    assert read_scowl(rows) == {
        ("offer", "v"): {"": {"offered", "offering", "offers"}},
        ("color", "n"): {"": {"colors", "colours"}},
    }


def test_regional_continuations_do_not_cross_spelling_families():
    morph = EnglishMorphology(
        [
            "50: A: - <v>: colored, coloring, colors",
            "35: B: colour <v>",
            "35: A: color <v>",
            "50: B: - <v>: coloured, colouring, colours",
            "85: A: - <v>: bogus, -, -",
            "",
            "35: - <v>: orphan, -, -",
            "",
            "35: luggage <n>: luggages~",
            "35: - <n>: luggage's",
            "",
            "35: get <v>: got, (got | ?: gotten), getting, (gets | @: getteth)",
        ],
        {},
    )
    assert morph.forms("color", "v") == {"colored", "coloring", "colors"}
    assert morph.forms("colour", "v") == {"coloured", "colouring", "colours"}
    assert morph.forms("luggage", "n") == set()
    assert morph.forms("get", "v") == {"got", "gotten", "getting", "gets"}


def test_wordnet_domain_and_examples_select_the_right_paradigm_without_fixed_ids():
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        english(
            db,
            BytesIO(b"""
              <Lexicon>
                <LexicalEntry><Lemma writtenForm="fly" partOfSpeech="v"/>
                  <Form writtenForm="flew"/>
                  <Sense id="sport" synset="a"/><Sense id="motion" synset="b"/></LexicalEntry>
                <LexicalEntry><Lemma writtenForm="baseball" partOfSpeech="n"/>
                  <Sense id="game" synset="c"/></LexicalEntry>
                <Synset id="a"><Definition>hit a fly</Definition>
                  <SynsetRelation relType="domain_topic" target="c"/></Synset>
                <Synset id="b"><Definition>travel in the air</Definition>
                  <Example>They flew to England</Example></Synset>
                <Synset id="c"><Definition>a game</Definition></Synset>
              </Lexicon>"""),
            [
                "35: fly <v> {baseball}: flied, flying, flies",
                "",
                "35: fly <v> {flight}: flew, flown, flying, flies",
            ],
        )
        assert set(
            db.execute("""
            SELECT f.lemma,s.gloss FROM forms f JOIN senses s ON s.id=f.sense
            WHERE f.lemma IN ('flied','flew','flown')
        """)
        ) == {("flied", "hit a fly"), ("flew", "travel in the air"), ("flown", "travel in the air")}


@pytest.mark.parametrize(
    "lemma,irregular,regular",
    [
        ("ring", "rang", "ringed"),
        ("relay", "relaid", "relayed"),
        ("retread", "retrod", "retreaded"),
    ],
)
def test_instrumental_derivation_can_only_choose_an_attested_paradigm(lemma, irregular, regular):
    rows = [
        f"35: {lemma} <v> {{one}}: {irregular}, -, -",
        "",
        f"35: {lemma} <v> {{two}}: {regular}, -, -",
    ]
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        english(
            db,
            BytesIO(
                f"""
          <Lexicon>
            <LexicalEntry><Lemma writtenForm="{lemma}" partOfSpeech="v"/>
              <Form writtenForm="{irregular}"/>
              <Sense id="tool" synset="a">
                <SenseRelation relType="uses" target="object"/>
                <SenseRelation relType="derivation" target="object"/>
              </Sense>
              <Sense id="other" synset="b"/>
            </LexicalEntry>
            <LexicalEntry><Lemma writtenForm="{lemma}" partOfSpeech="n"/>
              <Sense id="object" synset="c"/></LexicalEntry>
            <Synset id="a"><Definition>use a tool</Definition></Synset>
            <Synset id="b"><Definition>unrelated</Definition></Synset>
            <Synset id="c" lexfile="noun.artifact"><Definition>a tool</Definition></Synset>
          </Lexicon>""".encode()
            ),
            rows,
        )
        assert set(
            db.execute("""
            SELECT f.lemma,s.gloss FROM forms f JOIN senses s ON s.id=f.sense
            WHERE s.gloss!='a tool'
        """)
        ) == {(regular, "use a tool"), (irregular, "unrelated")}
    # Removing the attested regular paradigm may not synthesize the missing form.
    restricted = EnglishMorphology(rows[:1], {})
    assert regular not in restricted.forms(lemma, "v", instruments={"uses"})


def test_pinned_source_preserves_regional_spellings_and_labeled_paradigms():
    path = DATA / "scowl-pre.txt"
    if not path.exists():
        pytest.skip("CI and full builds prepare the pinned English morphology source")
    verify(path, ENGLISH_MORPHOLOGY[path.name][1])
    with path.open(encoding="utf-8") as stream:
        morph = EnglishMorphology(stream, {})
    assert {"employees"} == morph.forms("employee", "n")
    assert "organisations" not in morph.forms("organization", "n")
    assert "organizations" in morph.forms("organization", "n")
    assert "organisations" in morph.forms("organisation", "n")
    assert "singeing" in morph.forms("singe", "v")
    assert "singing" not in morph.forms("singe", "v")
    assert "rang" in morph.forms("ring", "v", "a sound")
    assert "rang" not in morph.forms("ring", "v", instruments={"uses"})
    assert "ringed" in morph.forms("ring", "v", instruments={"uses"})
    assert "flies" in morph.forms("fly", "v", "baseball")
    assert "flew" not in morph.forms("fly", "v", "baseball")


def test_primary_sense_wins_over_cross_listed_legacy_spelling():
    rows = [
        "35: wind <v> {blow}: (winded | ~: wound), winding, winds",
        "",
        "35: wind <v> {curve}: (wound | ~: winded), winding, winds",
        "",
        "35: person <n>: (persons | ~: people)",
    ]
    morph = EnglishMorphology(rows, {("wind", "v"): {"wound"}})
    assert morph.forms("wind", "v", "coil a spring") == {"wound", "winding", "winds"}
    assert morph.forms("wind", "v", "blow") == {"winded", "winding", "winds"}
    assert morph.forms("person", "n") == {"persons", "people"}


def test_only_compatible_paradigms_inherit_disconnected_slots():
    rows = [
        "35: program <v>: programmed, programming, programs",
        "",
        "35: program <v> {computer program}: programmed, -, programs",
        "",
        "35: shine <v>: shone, shining, shines",
        "",
        "35: shine <v> {polish}: shined, shining, shines",
    ]
    morph = EnglishMorphology(rows, {})
    assert "programming" in morph.forms("program", "v", "write a computer program")
    assert "shone" not in morph.forms("shine", "v", "polish")


def test_ambiguous_means_relation_needs_lexical_support():
    rows = [
        "35: spit <v> {pierce}: spitted, spitting, spits",
        "",
        "35: spit <v> {saliva}: (spit | ~: spat), spitting, spits",
    ]
    for past in [{"spat", "spitted"}, {"spat"}]:
        morph = EnglishMorphology(rows, {("spit", "v"): past})
        forms = morph.forms("spit", "v", "drive a skewer through", instruments={"by_means_of"})
        assert ("spitted" in forms) == ("spitted" in past)
        assert ("spat" in forms) != ("spitted" in past)
