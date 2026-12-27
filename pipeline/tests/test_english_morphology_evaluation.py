import sqlite3
from collections import Counter
from contextlib import closing
from io import BytesIO

import pytest

from evaluation.english_morphology import evaluate, sense_links, tokens, verb_inventory
from study_pipeline.lexicon import SCHEMA, key


def test_missing_pos_cannot_reduce_the_number_of_expected_senses():
    source = BytesIO(b"""<Lexicon>
        <LexicalEntry><Lemma writtenForm="move" partOfSpeech="v"/>
          <Sense id="one"/><Sense id="two"/><Sense id="three"/>
        </LexicalEntry>
        <LexicalEntry><Lemma writtenForm="move" partOfSpeech="n"/>
          <Sense id="noun"/>
        </LexicalEntry>
    </Lexicon>""")
    inventory = verb_inventory(source, ["move"])
    assert inventory == {"move": {key("en", s) for s in ("one", "two", "three")}}
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        for sid in inventory["move"]:
            db.execute("INSERT INTO senses VALUES(?,'en','move','example','')", (sid,))
            db.execute("INSERT INTO usage_hints VALUES(?,'verb','','')", (sid,))
        db.execute(
            "UPDATE usage_hints SET part_of_speech='noun' WHERE sense=?", (key("en", "one"),)
        )
        with pytest.raises(ValueError, match="changed verb senses"):
            sense_links(db, inventory, shared=[("move", "moved")], contrasts=[])


def test_lemma_coverage_and_sense_errors_have_different_denominators():
    lines = [
        "1\tMoved\tmove\tVERB\tVBD",
        "2\tmoved\tmove\tVERB\tVBD",
        "3\tmisses\tmiss\tVERB\tVBZ",
        "4\tmove\tmove\tVERB\tVBP",
        "5-6\tignored\tignore\tVERB\tVBD",
    ]
    counts = Counter(tokens(lines))
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        db.executescript("""
            INSERT INTO senses VALUES ('a','en','move','relocate',''),
                                      ('b','en','move','affect',''),
                                      ('c','en','lie','deceive',''),
                                      ('d','en','lie','recline','');
            INSERT INTO usage_hints SELECT id,'verb','','' FROM senses;
            INSERT INTO forms VALUES ('moved','','a',0),('moved','','b',0),
                                     ('lied','','c',0),('lay','','d',0);
        """)
        cases = {
            "inventory": {"move": {"a", "b"}, "lie": {"c", "d"}},
            "shared": [("move", "moved")],
            "contrasts": [("lie", "deceive", "lied", "recline", "lay")],
        }
        baseline = evaluate(db, counts)
        assert baseline["verb"] == Counter(
            tokens=3, hit_tokens=2, types=2, hit_types=1, unknown_lemma_tokens=1
        )
        assert sense_links(db, **cases) == (Counter(required=4, forbidden=2), [])
        db.execute("DELETE FROM forms WHERE sense='b'")
        db.execute("INSERT INTO forms VALUES ('lied','','d',0)")
        assert evaluate(db, counts) == baseline
        results, errors = sense_links(db, **cases)
        assert results == Counter(required=4, forbidden=2, missing=1, spurious=1)
        assert errors == ["missing: moved -> b", "spurious: lied -> d"]
        db.execute("UPDATE senses SET gloss='deceive' WHERE id='d'")
        with pytest.raises(ValueError, match="Ambiguous"):
            sense_links(db, **cases)
