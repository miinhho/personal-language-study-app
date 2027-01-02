"""Dependencies and integrity evidence for the published SQLite dictionary."""

import json
from hashlib import sha256
from importlib.metadata import version
from importlib.resources import files

from .conversation import RESOURCE
from .encoder import encoder_id
from .lexicon import SCHEMA
from .packing import PACK_SQL, PHYSICAL_TABLES, STORAGE_VERSION
from .sources import DICTIONARIES, ENGLISH_MORPHOLOGY, JAPANESE_MORPHOLOGY, inflection_resources

LANGUAGES = ("en", "ja")
INPUTS = {
    "en": (*ENGLISH_MORPHOLOGY, "oewn.xml.gz"),
    "ja": (*JAPANESE_MORPHOLOGY, "jmdict.zip"),
}


def digest(value):
    return sha256(json.dumps(value, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def dependencies(k):
    # Hash importer resources independently. Changing e.g. SCOWL must not
    # invalidate the Japanese lexicon or dictate whether vectors changed.
    root = files(__package__)
    result = {
        "schema": digest(SCHEMA),
        "storage": digest((STORAGE_VERSION, PACK_SQL)),
        "encoder": encoder_id(),
        "search": digest(("flat-ip:distinct-lemma:exclude-own-v1", k, version("faiss-cpu"))),
    }
    for lang in LANGUAGES:
        module = "english" if lang == "en" else "japanese"
        paths = ["lexicon.py", module + ".py", f"morphology/{module}.py"]
        inputs = {name: DICTIONARIES[name] for name in INPUTS[lang]}
        if lang == "en":
            paths += ["conversation.py", "data/" + RESOURCE, "morphology/scowl.py"]
            inputs["lemminflect"] = sorted(inflection_resources())
        for path in paths:
            inputs[path] = sha256(root.joinpath(path).read_bytes()).hexdigest()
        result[lang] = digest(inputs)
    return result


def catalog_key(db, lang):
    """Fingerprint imported data other than forms, before adding generated edges."""
    key = sha256()
    for query in (
        "SELECT * FROM senses WHERE lang=? ORDER BY id",
        """SELECT h.* FROM usage_hints h JOIN senses s ON h.sense=s.id
           WHERE s.lang=? ORDER BY h.sense""",
        """SELECT r.* FROM relations r JOIN senses s ON r.source=s.id
           WHERE s.lang=? ORDER BY r.source,r.kind,r.target""",
    ):
        for row in db.execute(query, (lang,)):
            key.update(repr(row).encode())
    return key.hexdigest()


def graph_key(search, rows, vectors):
    # The spelling determines deduplication. A single new sense can alter
    # other sources' top-k, even when all their vectors were already cached.
    key = sha256(search.encode())
    for sid, lemma, _ in rows:
        key.update(json.dumps([sid, lemma], ensure_ascii=False).encode())
    key.update(memoryview(vectors).cast("B"))
    return key.hexdigest()


def content_digest(db):
    """Cover the actual tables, including forms and native relations, without a graph search."""
    key = sha256()
    tables = ("senses", "forms", "usage_hints", "provenance", "relations", "embeddings")
    if db.execute("PRAGMA user_version").fetchone() == (STORAGE_VERSION,):
        tables = PHYSICAL_TABLES
    for table in tables:
        key.update(table.encode())
        # Scan in physical order: rowid for ordinary tables and primary key
        # for WITHOUT ROWID. Avoid sorting the complete set of vector blobs.
        for row in db.execute(f"SELECT * FROM {table} NOT INDEXED"):
            if table == "embeddings":
                key.update(row[0].encode())
                key.update(row[1])
            else:
                key.update(repr(row).encode())
    return key.hexdigest()


def read_manifest(db):
    values = dict(db.execute("SELECT name,value FROM build_manifest"))
    if not values or values.pop("seal", None) != digest(values):
        raise ValueError("Incomplete or modified build manifest")
    if content_digest(db) != values["content"]:
        raise ValueError("Dictionary content changed since publication")
    return values


def seal(db, values):
    values["content"] = content_digest(db)
    values["seal"] = digest(values)
    db.executemany("INSERT INTO build_manifest VALUES(?,?)", values.items())
