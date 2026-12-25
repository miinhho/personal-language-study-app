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


# Ordinal zero denotes a search alias, never an authored JMdict spelling.
# Don't resolve dictionary cross-references or expand embeddings through aliases.
ALIAS = "INSERT OR IGNORE INTO forms VALUES(?, '', ?, 0)"
UNCHANGED_PAST = frozenset(
    "beset broadcast burst cast cost crosscut cut hit hurt inset let offset put read reset set "
    "shut slit split spread sublet typeset underbid undercut upset".split()
)
# The pinned OEWN attaches principal parts to the entry. These senses instead
# have a regular past. Key by source ID so unrelated phrasal verbs stay intact.
SENSE_PAST = {
    "oewn-lie__2.32.00..": ({"lay", "lain"}, "lied"),
    "oewn-hang__2.41.00..": ({"hung"}, "hanged"),
    "oewn-ring__2.35.00..": ({"rang", "rung"}, "ringed"),
    "oewn-ring__2.35.03..": ({"rang", "rung"}, "ringed"),
    "oewn-shine__2.35.00..": ({"shone"}, "shined"),
    "oewn-fly__2.35.01..": ({"flew", "flown"}, "flied"),
}


def verb_forms(lemma, irregular):
    # OEWN records irregulars on the head verb, e.g. took → take → take off.
    head, space, tail = lemma.partition(" ")
    if not head.isascii() or not head.isalpha():
        return
    if tail:
        # A dictionary-supplied multi-word form already contains its particle.
        yield from sorted(irregular.get(lemma, ()))
    forms = set(irregular.get(head, ()))
    # The pinned OEWN lists "singing" for both sing and singe.
    if head == "singe":
        forms.discard("singing")
        forms.add("singeing")
    if head == "taxi":
        forms.add("taxiing")
    if head == "travel":
        forms.add("traveling")
    if head == "be":
        forms.add("being")
    else:
        consonant_y = len(head) > 1 and head.endswith("y") and head[-2] not in "aeiou"
        if head != "have":
            if consonant_y:
                forms.add(head[:-1] + "ies")
            elif head.endswith(("ch", "sh", "s", "x", "z")) or head in {"do", "go"}:
                forms.add(head + "es")
            else:
                forms.add(head + "s")
        if not any(f.endswith("ing") for f in forms):
            drop_e = head.endswith("e") and not head.endswith(("ee", "oe", "ye"))
            forms.add((head[:-1] if drop_e else head) + "ing")
        # OEWN can supply only a participle (die → dying) or only an alternate
        # past (show → shown). Some verbs have no distinct past form at all.
        has_past = any(not form.endswith("ing") for form in irregular.get(head, ()))
        if head in {"sled", "bulldog"}:
            forms.add(head + head[-1] + "ed")
        elif (not has_past and head not in UNCHANGED_PAST) or head in {
            "burn",
            "dream",
            "learn",
            "light",
            "saw",
            "show",
            "spell",
            "travel",
        }:
            forms.add(head[:-1] + "ied" if consonant_y else head.removesuffix("e") + "ed")
    for form in sorted(forms):
        yield form + space + tail


def verb_aliases(verbs, irregular):
    for lemma, senses in verbs.items():
        forms = set(verb_forms(lemma, irregular))
        for source, sid in senses:
            applicable = forms
            if source in SENSE_PAST:
                remove, past = SENSE_PAST[source]
                applicable = (forms - remove) | {past}
            for form in sorted(applicable):
                yield form, sid


def english(db: sqlite3.Connection, stream):
    members = defaultdict(list)
    definitions = {}
    links = []
    verbs = defaultdict(list)
    irregular = defaultdict(set)
    for _, element in iterparse(stream):
        if element.tag == "LexicalEntry":
            attrs = element.find("Lemma").attrib
            lemma = clean(attrs["writtenForm"])
            is_verb = attrs.get("partOfSpeech") == "v"
            if is_verb:
                for form in element.findall("Form"):
                    irregular[lemma].add(clean(form.attrib["writtenForm"]))
            for sense in element.findall("Sense"):
                sid = key("en", sense.attrib["id"])
                members[sense.attrib["synset"]].append((sid, lemma))
                if is_verb:
                    verbs[lemma].append((sense.attrib["id"], sid))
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
    db.executemany(ALIAS, verb_aliases(verbs, irregular))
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


# Dictionary ending, polite stem, negative stem, te-form ending.
GODAN = {
    "v5u": ("う", "い", "わ", "って"),
    "v5k": ("く", "き", "か", "いて"),
    "v5k-s": ("く", "き", "か", "って"),
    "v5g": ("ぐ", "ぎ", "が", "いで"),
    "v5s": ("す", "し", "さ", "して"),
    "v5t": ("つ", "ち", "た", "って"),
    "v5n": ("ぬ", "に", "な", "んで"),
    "v5b": ("ぶ", "び", "ば", "んで"),
    "v5m": ("む", "み", "ま", "んで"),
    "v5r": ("る", "り", "ら", "って"),
}


def japanese_forms(word, tags):
    for tag in tags:
        if tag in GODAN:
            ending, polite, negative, te = GODAN[tag]
            if not word.endswith(ending):
                continue
            stem = word[:-1]
        elif tag in {"v1", "v1-s"} and word.endswith("る"):
            stem, polite, negative, te = word[:-1], "", "", "て"
        elif tag == "vs":
            yield word + "する"
            stem, polite, negative, te = word, "し", "し", "して"
        elif tag == "vs-i" and word.endswith("する"):
            stem, polite, negative, te = word[:-2], "し", "し", "して"
        elif tag == "vk" and word.endswith("来る"):
            stem, polite, negative, te = word[:-1], "", "", "て"
        elif tag == "vk" and word.endswith("くる"):
            stem, polite, negative, te = word[:-2], "き", "こ", "きて"
        elif tag == "adj-i" and word.endswith("い") and word != "いい":
            for ending in ("かった", "くて", "くない", "くなかった"):
                yield word[:-1] + ending
            continue
        else:
            continue
        yield stem + te
        yield stem + te[:-1] + ("だ" if te.endswith("で") else "た")
        if word not in {"ある", "有る", "在る"}:
            yield stem + negative + "ない"
            yield stem + negative + "なかった"
        for ending in ("ます", "ました", "ません", "ませんでした"):
            yield stem + polite + ending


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
            tags = sense.get("partOfSpeech", ())
            aliases = {r for form, r in forms if r != form}
            for form, reading in forms:
                aliases.update(japanese_forms(form, tags))
                if reading != form:
                    aliases.update(japanese_forms(reading, tags))
            db.executemany(ALIAS, ((form, sid) for form in sorted(aliases)))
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
            SELECT DISTINCT sense FROM forms WHERE lemma=? AND ordinal>0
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
