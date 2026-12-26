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


@pytest.mark.parametrize(
    ("lemma", "ids", "context"),
    [
        ("can", {"can-ability", "can-permission", "can-request"}, "I can read this sign."),
        (
            "could",
            {"could-ability", "could-possibility", "could-request"},
            "Could you help me with this bag?",
        ),
        ("would", {"would-request", "would-conditional"}, "Would you open the window?"),
        ("should", {"should-advice", "should-expectation"}, "You should bring an umbrella."),
        ("may", {"may-possibility", "may-permission"}, "May I borrow your pen?"),
        ("must", {"must-obligation", "must-inference"}, "Visitors must sign in."),
        (
            "excuse me",
            {"excuse-me-attention", "excuse-me-apology"},
            "Excuse me, where is the station?",
        ),
        ("I'm sorry", {"im-sorry-apology", "im-sorry-sympathy"}, "I'm sorry I missed your call."),
        ("no problem", {"no-problem-response"}, "No problem, I'm happy to help."),
        ("can't", {"cant-ability", "cant-permission"}, "I can't hear you."),
    ],
)
def test_conversational_senses(db, lemma, ids, context):
    assert conversation(db) == 22
    rows = db.execute(
        """SELECT s.id,s.gloss,h.part_of_speech,h.register_note,h.synset_example
           FROM senses s JOIN usage_hints h ON h.sense=s.id WHERE s.lemma=?""",
        (lemma,),
    ).fetchall()
    assert {row[0] for row in rows} == {PREFIX + id_ for id_ in ids}
    assert all(all(row[1:]) for row in rows)
    assert context in {row[4] for row in rows}
    assert len({row[1] for row in rows}) == len(rows)


def test_provenance_aliases_and_existing_ids(db):
    old = key("en", "oewn-can__2.30.00..")
    db.execute("INSERT INTO senses VALUES(?,'en','can','existing definition','')", (old,))
    assert conversation(db) == 22
    assert db.execute("SELECT gloss FROM senses WHERE id=?", (old,)).fetchone() == (
        "existing definition",
    )
    for spelling, target in [("i'm sorry", "im-sorry-apology"), ("can’t", "cant-ability")]:
        assert db.execute(
            "SELECT sense FROM forms WHERE lemma=? AND sense=?", (spelling, PREFIX + target)
        ).fetchone()
    raw = files("study_pipeline").joinpath("data", RESOURCE).read_bytes()
    assert db.execute("SELECT url,sha256 FROM provenance WHERE name=?", (RESOURCE,)).fetchone() == (
        f"package:study_pipeline/data/{RESOURCE}",
        sha256(raw).hexdigest(),
    )
    assert len(json.loads(raw)) == 22
