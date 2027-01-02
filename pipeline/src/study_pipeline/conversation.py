"""Import the project-authored English conversation supplement."""

import json
from hashlib import sha256
from importlib.resources import files

from .lexicon import ALIAS, insert_sense

RESOURCE = "english_conversation.json"
PREFIX = "en-project-conversation-"


def conversation(db):
    raw = files("study_pipeline").joinpath("data", RESOURCE).read_bytes()
    entries = json.loads(raw)
    ids = [PREFIX + entry["id"] for entry in entries]
    if len(ids) != len(set(ids)):
        raise ValueError("Duplicate conversation sense ID")
    aliases = set()
    for public_id, entry in zip(ids, entries, strict=True):
        lemma = entry["lemma"]
        sid = insert_sense(db, public_id, "en", lemma, entry["gloss"])
        db.execute(
            "INSERT INTO usage_hints VALUES(?,?,?,?)",
            (sid, entry["pos"], entry["note"], entry["example"]),
        )
        # English lookup folds case but keeps apostrophes intact.
        for form in {lemma.lower(), lemma.replace("'", "’"), lemma.lower().replace("'", "’")}:
            if form != lemma:
                aliases.add((form, sid))
    db.executemany(ALIAS, sorted(aliases))
    db.execute(
        "INSERT INTO provenance VALUES(?,?,?)",
        (RESOURCE, f"package:study_pipeline/data/{RESOURCE}", sha256(raw).hexdigest()),
    )
    return len(entries)
