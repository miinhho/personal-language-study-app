import json
import sqlite3
from contextlib import closing
from hashlib import sha256
from importlib.resources import files

import pytest

from study_pipeline.conversation import PREFIX, RESOURCE, conversation
from study_pipeline.lexicon import SCHEMA, key


@pytest.fixture
def db():
    with closing(sqlite3.connect(":memory:")) as db:
        db.execute("PRAGMA foreign_keys=ON")
        db.executescript(SCHEMA)
        yield db


def test_each_conversation_id_preserves_its_own_definition_and_example(db):
    entries = json.loads(files("study_pipeline").joinpath("data", RESOURCE).read_bytes())
    expected = {
        PREFIX + e["id"]: (e["lemma"], e["gloss"], e["pos"], e["note"], e["example"])
        for e in entries
    }
    assert conversation(db) == len(expected) == len(entries)
    actual = {
        sid: tuple(fields)
        for sid, *fields in db.execute(
            """SELECT public_id,lemma,gloss,part_of_speech,register_note,synset_example
               FROM senses JOIN usage_hints ON id=sense"""
        )
    }
    assert actual == expected
    assert all(all(row) for row in actual.values())
    assert len({row[:2] for row in actual.values()}) == len(entries)


def test_modal_examples_stay_with_their_intended_sense(db):
    # Check the authored data too. An import round-trip alone cannot detect
    # an accidentally transposed definition or example in the source.
    conversation(db)
    for sid, meaning, example in [
        ("can-ability", "able to", "read this sign"),
        ("can-permission", "permission", "sit here"),
        ("can-request", "ask someone", "close the door"),
        ("could-ability", "able to", "when I was six"),
        ("could-possibility", "possible", "could be late"),
        ("could-request", "ask someone", "help me"),
        ("cant-ability", "unable", "hear you"),
        ("cant-permission", "not permitted", "park here"),
    ]:
        gloss, sample = db.execute(
            """SELECT gloss,synset_example FROM senses JOIN usage_hints ON id=sense
               WHERE public_id=?""",
            (PREFIX + sid,),
        ).fetchone()
        assert meaning in gloss and example in sample, sid


def test_provenance_aliases_and_existing_ids(db):
    old = key("en", "oewn-can__2.30.00..")
    db.execute("INSERT INTO senses VALUES(17,?,'en','can','existing definition','')", (old,))
    conversation(db)
    assert db.execute("SELECT gloss FROM senses WHERE public_id=?", (old,)).fetchone() == (
        "existing definition",
    )
    for spelling, target in [("i'm sorry", "im-sorry-apology"), ("can’t", "cant-ability")]:
        assert db.execute(
            """SELECT sense FROM forms f JOIN senses s ON s.id=f.sense
               WHERE f.lemma=? AND s.public_id=?""",
            (spelling, PREFIX + target),
        ).fetchone()
    raw = files("study_pipeline").joinpath("data", RESOURCE).read_bytes()
    assert db.execute("SELECT url,sha256 FROM provenance WHERE name=?", (RESOURCE,)).fetchone() == (
        f"package:study_pipeline/data/{RESOURCE}",
        sha256(raw).hexdigest(),
    )
