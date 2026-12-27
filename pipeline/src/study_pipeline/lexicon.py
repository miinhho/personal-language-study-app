"""Shared dictionary schema, normalization and stable pinned-edition identifiers."""

from hashlib import sha256
from importlib.resources import files
from unicodedata import normalize

SCHEMA = files(__package__).joinpath("lexicon.sql").read_text(encoding="utf-8")
EDGE = "INSERT OR IGNORE INTO relations VALUES(?,?,?,1.0)"


def clean(value: str) -> str:
    return normalize("NFC", " ".join(value.split()))


def key(lang: str, source: str) -> str:
    return lang + "-" + sha256(source.encode()).hexdigest()[:24]


# Zero denotes an ordinary alias. Potentials (-1) precede continuatives (-2).
# Positive ordinals identify authored JMdict spellings.
ALIAS = "INSERT OR IGNORE INTO forms VALUES(?, '', ?, 0)"
DERIVED_ALIAS = "INSERT OR IGNORE INTO forms VALUES(?, '', ?, -1)"
STEM_ALIAS = "INSERT OR IGNORE INTO forms VALUES(?, '', ?, -2)"
