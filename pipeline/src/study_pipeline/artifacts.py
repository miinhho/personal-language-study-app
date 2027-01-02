"""Dependencies and integrity evidence for the published SQLite dictionary."""

import json
from hashlib import sha256
from importlib.metadata import version
from importlib.resources import files

from .conversation import RESOURCE
from .encoder import encoder_id
from .lexicon import SCHEMA
from .sources import DICTIONARIES, ENGLISH_MORPHOLOGY, JAPANESE_MORPHOLOGY, inflection_resources

REFRESH_SQL = files(__package__).joinpath("refresh.sql").read_text(encoding="utf-8")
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
        "schema": digest((SCHEMA, REFRESH_SQL)),
        "encoder": encoder_id(),
        "search": digest(
            ("flat-ip:unit-f16:distinct-lemma:exclude-own-v1", k, version("faiss-cpu"))
        ),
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


def graph_key(manifest, rows):
    # IDs are local to one database. Use the public ID and the exact encoder
    # input in stable public-ID order to recognize unchanged neighborhoods.
    key = sha256((manifest["encoder"] + manifest["search"]).encode())
    for public_id, lemma, text in rows:
        key.update(json.dumps([public_id, lemma, text], ensure_ascii=False).encode())
    return key.hexdigest()


def content_digest(db):
    """Cover the actual tables, including forms and native relations, without a graph search."""
    key = sha256()
    tables = (
        "senses",
        "forms",
        "usage_hints",
        "provenance",
        "relation_kinds",
        "relations",
        "embeddings",
    )
    for table in tables:
        key.update(table.encode())
        # Scan in physical order: rowid for ordinary tables and primary key
        # for WITHOUT ROWID. Avoid sorting the complete set of vector blobs.
        for row in db.execute(f"SELECT * FROM {table} NOT INDEXED"):
            if table == "embeddings":
                key.update(row[0].to_bytes(8, "little"))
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
    db.execute("DELETE FROM build_manifest")
    db.executemany("INSERT INTO build_manifest VALUES(?,?)", values.items())
