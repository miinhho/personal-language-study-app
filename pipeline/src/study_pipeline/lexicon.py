"""Shared dictionary schema, normalization and stable pinned-edition identifiers."""

from hashlib import sha256
from importlib.resources import files
from unicodedata import normalize

SCHEMA = files(__package__).joinpath("lexicon.sql").read_text(encoding="utf-8")
SCORE_SCALE = 1 << 24


def clean(value: str) -> str:
    return normalize("NFC", " ".join(value.split()))


def key(lang: str, source: str) -> str:
    return lang + "-" + sha256(source.encode()).hexdigest()[:24]


def insert_sense(db, public_id, lang, lemma, gloss, reading=""):
    return db.execute(
        "INSERT INTO senses(public_id,lang,lemma,gloss,reading) VALUES(?,?,?,?,?)",
        (public_id, lang, lemma, gloss, reading),
    ).lastrowid


def add_relations(db, edges):
    """Source dictionaries provide named links with a unit score."""
    kinds = dict(db.execute("SELECT name,id FROM relation_kinds"))

    def rows():
        for source, target, name in edges:
            if name not in kinds:
                kinds[name] = db.execute(
                    "INSERT INTO relation_kinds(name) VALUES(?)", (name,)
                ).lastrowid
            yield source, target, kinds[name], SCORE_SCALE

    db.executemany(
        """INSERT INTO relations VALUES(?,?,?,?)
        ON CONFLICT(source,kind,target) DO NOTHING""",
        rows(),
    )


# Zero denotes an ordinary alias. Potentials (-1) precede continuatives (-2).
# Positive ordinals identify authored JMdict spellings.
ALIAS = "INSERT OR IGNORE INTO forms VALUES(?, '', ?, 0)"
DERIVED_ALIAS = "INSERT OR IGNORE INTO forms VALUES(?, '', ?, -1)"
STEM_ALIAS = "INSERT OR IGNORE INTO forms VALUES(?, '', ?, -2)"
