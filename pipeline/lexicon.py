"""Build the PC's read-only dictionary, replacing it only after validation."""

import gzip
import sqlite3
from collections import defaultdict
from contextlib import closing
from hashlib import sha256
from itertools import permutations, product
from pathlib import Path
from tempfile import TemporaryDirectory
from unicodedata import normalize
from xml.etree.ElementTree import iterparse
from zipfile import ZipFile

import ijson

from sources import DATA, DICTIONARIES, prepare

SCHEMA = """
CREATE TABLE senses(
    id TEXT PRIMARY KEY, lang TEXT NOT NULL CHECK(lang IN ('en','ja')),
    lemma TEXT NOT NULL CHECK(length(lemma)>0), gloss TEXT NOT NULL CHECK(length(gloss)>0),
    reading TEXT NOT NULL
);
CREATE TABLE relations(
    source TEXT NOT NULL REFERENCES senses(id),
    target TEXT NOT NULL REFERENCES senses(id) CHECK(target<>source),
    kind TEXT NOT NULL, score REAL NOT NULL CHECK(score BETWEEN -1 AND 1),
    PRIMARY KEY(source,kind,target)
) WITHOUT ROWID;
CREATE TABLE provenance(name TEXT PRIMARY KEY, url TEXT NOT NULL, sha256 TEXT NOT NULL);
CREATE TABLE forms(
    lemma TEXT NOT NULL, reading TEXT NOT NULL, sense TEXT NOT NULL REFERENCES senses(id),
    ordinal INTEGER NOT NULL, PRIMARY KEY(lemma,reading,sense)
) WITHOUT ROWID;
"""
EDGE = "INSERT OR IGNORE INTO relations VALUES(?,?,?,1.0)"


def clean(value: str) -> str:
    return normalize("NFC", " ".join(value.split()))


def key(lang: str, source: str) -> str:
    return lang + "-" + sha256(source.encode()).hexdigest()[:24]


def english(db: sqlite3.Connection, stream):
    members = defaultdict(list)
    definitions = {}
    links = []
    for _, element in iterparse(stream):
        if element.tag == "LexicalEntry":
            lemma = clean(element.find("Lemma").attrib["writtenForm"])
            for sense in element.findall("Sense"):
                members[sense.attrib["synset"]].append((key("en", sense.attrib["id"]), lemma))
        elif element.tag == "Synset":
            group = element.attrib["id"]
            definitions[group] = clean(element.findtext("Definition"))
            for link in element.findall("SynsetRelation"):
                kind = link.attrib["relType"]
                if kind in {"hypernym", "similar", "also"}:
                    links.append((group, link.attrib["target"], kind))
        else:
            continue
        element.clear()

    db.executemany(
        "INSERT INTO senses VALUES(?,'en',?,?,'')",
        (
            (sid, lemma, definitions[group])
            for group, items in members.items()
            for sid, lemma in items
        ),
    )
    db.executemany(
        EDGE,
        (
            (a, b, "synonym")
            for items in members.values()
            for (a, _), (b, _) in permutations(items, 2)
        ),
    )
    db.executemany(
        EDGE,
        (
            (a, b, kind)
            for group, target, kind in links
            for (a, _), (b, _) in product(members[group], members[target])
            if a != b
        ),
    )


def variants(word, sense):
    def allows(restrictions, text):
        return "*" in restrictions or text in restrictions

    for kana in word["kana"]:
        reading = kana["text"]
        if not allows(sense["appliesToKana"], reading):
            continue
        if not word["kanji"] or not kana["appliesToKanji"]:
            # A no-kanji reading can stand alone even when the sense also
            # permits a particular spelling (e.g. JMdict entry 1339160).
            yield clean(reading), clean(reading)
        for kanji in word["kanji"]:
            lemma = kanji["text"]
            if allows(sense["appliesToKanji"], lemma) and allows(kana["appliesToKanji"], lemma):
                yield clean(lemma), clean(reading)


def japanese(db: sqlite3.Connection, stream, labels: dict[str, str]):
    links = []
    for word in ijson.items(stream, "words.item"):
        for number, sense in enumerate(word["sense"], 1):
            forms = list(variants(word, sense))
            if not forms:
                raise ValueError(f"No valid reading for {word['id']} sense {number}")
            lemma, reading = forms[0]
            gloss = "; ".join(clean(g["text"]) for g in sense["gloss"] if g["lang"] == "eng")
            sid = key("ja", f"{word['id']}:{number}:{gloss}")
            if "uk" in sense["misc"] and not any(k["common"] for k in word["kanji"]):
                # Common loanwords may have only a rare ateji as their written form.
                lemma = reading
                forms.append((lemma, reading))
            if sense["field"]:
                domain = ", ".join(labels[tag] for tag in sense["field"])
                gloss = f"[{domain}] {gloss}"
            db.execute("INSERT INTO senses VALUES(?,'ja',?,?,?)", (sid, lemma, gloss, reading))
            db.executemany(
                "INSERT OR IGNORE INTO forms VALUES(?,?,?,?)",
                [(form, r, sid, number) for form, r in forms],
            )
            for kind in ("related", "antonym"):
                for ref in sense[kind]:
                    ordinal = ref[-1] if isinstance(ref[-1], int) else None
                    spelling = clean(ref[0])
                    kana = clean(ref[1]) if len(ref) > 1 and isinstance(ref[1], str) else None
                    links.append((sid, kind, spelling, kana, ordinal))

    # Never attach ambiguous cross-references to an arbitrary sense.
    for sid, kind, spelling, kana, ordinal in links:
        targets = db.execute(
            """
            SELECT DISTINCT sense FROM forms WHERE lemma=?
                AND (? IS NULL OR reading=?) AND (? IS NULL OR ordinal=?) LIMIT 2
        """,
            (spelling, kana, kana, ordinal, ordinal),
        ).fetchall()
        if len(targets) == 1 and targets[0][0] != sid:
            db.execute(EDGE, (sid, targets[0][0], kind))


def build(path: Path):
    prepare(DICTIONARIES)
    with TemporaryDirectory(dir=path.parent) as stage:
        temp = Path(stage) / "build.sqlite"
        with closing(sqlite3.connect(temp)) as db, db:
            db.executescript(SCHEMA)
            db.executemany(
                "INSERT INTO provenance VALUES(?,?,?)", [(k, *v) for k, v in DICTIONARIES.items()]
            )
            with gzip.open(DATA / "oewn.xml.gz") as stream:
                english(db, stream)
            with ZipFile(DATA / "jmdict.zip") as archive:
                name = "jmdict-eng-3.6.2.json"
                with archive.open(name) as stream:
                    labels = next(ijson.items(stream, "tags"))
                with archive.open(name) as stream:
                    japanese(db, stream, labels)
            db.execute("CREATE INDEX by_lemma ON senses(lang,lemma)")
            db.execute("CREATE INDEX by_similarity ON relations(source,score DESC)")
            if db.execute("PRAGMA foreign_key_check").fetchone():
                raise ValueError("Dangling dictionary reference")
            for lang in ("en", "ja"):
                (count,) = db.execute(
                    "SELECT count(*) FROM senses WHERE lang=?", (lang,)
                ).fetchone()
                if count < 100000:
                    raise ValueError(f"Incomplete {lang} import: {count}")
                print(lang, count)
            print(db.execute("SELECT kind,count(*) FROM relations GROUP BY kind").fetchall())
        temp.replace(path)


if __name__ == "__main__":
    build(DATA / "lexicon.sqlite")
