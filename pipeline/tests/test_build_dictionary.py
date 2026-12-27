import sqlite3
from contextlib import closing
from hashlib import sha256
from pathlib import Path

import numpy as np
import pytest

from study_pipeline import build
from study_pipeline.encoder import cache_key, encode
from study_pipeline.lexicon import SCHEMA
from study_pipeline.sources import DICTIONARIES, EMBEDDER
from study_pipeline.validation import check_sample, validate


class FakeEncoder:
    def __init__(self):
        self.calls = []

    def embed(self, texts):
        self.calls.extend(texts)
        return np.eye(384, dtype=np.float32)[[int(t.split(":")[0][-1]) for t in texts]]


def test_japanese_homographs_keep_reading_and_register_in_encoder_input():
    with closing(sqlite3.connect(":memory:")) as db:
        db.executescript(SCHEMA)
        db.executescript("""
            INSERT INTO senses VALUES
                ('a','ja','私','I','わたし'),('b','ja','私','I','わたくし'),
                ('c','ja','私','private','わたくし');
            INSERT INTO usage_hints VALUES ('a','pronoun','',''),('b','pronoun','formal','');
        """)
        assert build.sense_inputs(db, "ja") == [
            ("a", "私", "わたし: I"),
            ("b", "私", "わたくし formal: I"),
            ("c", "私", "private"),
        ]


@pytest.fixture
def dictionary(tmp_path, monkeypatch):
    def load(db):
        db.executemany(
            "INSERT INTO senses VALUES(?,?,?,'definition','')",
            [(f"{lang}{i}", lang, f"term{i}") for lang in ("en", "ja") for i in range(3)],
        )
        db.execute("INSERT INTO usage_hints SELECT id,'','','' FROM senses")

        return {"en": 3, "ja": 3}

    fake = FakeEncoder()
    monkeypatch.setattr(build, "prepare", lambda files: None)
    monkeypatch.setattr(build, "Encoder", lambda: fake)
    monkeypatch.setattr(build, "import_sources", load)
    return tmp_path / "lexicon.sqlite", fake


def test_full_rebuild_reuses_identical_inputs_across_languages_and_restarts(dictionary):
    path, model = dictionary
    build.rebuild(path)
    build.rebuild(path)
    assert model.calls == [f"term{i}: definition" for i in range(3)]
    with closing(sqlite3.connect(path)) as db:
        assert db.execute("SELECT count(*) FROM embeddings").fetchone() == (6,)
        assert db.execute("SELECT count(*) FROM relations").fetchone() == (12,)
        assert dict(db.execute("SELECT name,sha256 FROM provenance")) == {
            name: digest for name, (_, digest) in (DICTIONARIES | EMBEDDER).items()
        }
        # A dictionary-only sense must fail even if no edges refer to it.
        db.execute("INSERT INTO senses VALUES('extra','en','term9','new','')")
        with pytest.raises(ValueError, match="Incomplete embeddings"):
            validate(db, 20)


def test_existing_sense_cannot_silently_change_or_disappear(dictionary):
    path, _ = dictionary
    build.rebuild(path)
    with closing(sqlite3.connect(path)) as db, db:
        db.execute("UPDATE senses SET gloss='different' WHERE id='ja0'")
    before = path.read_bytes()
    with pytest.raises(ValueError, match="changed existing sense: ja0"):
        build.rebuild(path)
    assert path.read_bytes() == before


@pytest.mark.parametrize("kind", ["foreign", "mixed", "cache"])
def test_rebuild_never_modifies_another_database(dictionary, kind):
    path, model = dictionary
    target = path.with_name("encoder-cache.sqlite") if kind == "cache" else path
    with closing(sqlite3.connect(target)) as db, db:
        if kind == "mixed":
            db.executescript(SCHEMA)
            db.execute("INSERT INTO senses VALUES('en0','en','term0','definition','')")
        db.execute("CREATE TABLE events(payload)")
        db.execute("INSERT INTO events VALUES('personal history')")
    before = target.read_bytes()
    with pytest.raises(ValueError, match="Not a standalone"):
        build.rebuild(path)
    assert target.read_bytes() == before
    assert not model.calls
    assert not list(path.parent.glob("*/next.sqlite"))


@pytest.mark.parametrize("foreign", [True, False])
def test_rebuild_rechecks_destination_after_encoding(dictionary, monkeypatch, foreign):
    path, _ = dictionary
    original = build.build_staged

    def concurrent_change(*args):
        original(*args)
        with closing(sqlite3.connect(path)) as db, db:
            if foreign:
                db.execute("CREATE TABLE notes(text)")
                db.execute("INSERT INTO notes VALUES('keep')")
            else:
                db.executescript(SCHEMA)
                db.execute("INSERT INTO senses VALUES('new','en','term','definition','')")

    monkeypatch.setattr(build, "build_staged", concurrent_change)
    error = "Not a standalone" if foreign else "Dictionary changed"
    with pytest.raises(ValueError, match=error):
        build.rebuild(path)
    with closing(sqlite3.connect(path)) as db:
        if foreign:
            assert db.execute("SELECT text FROM notes").fetchall() == [("keep",)]
        else:
            assert db.execute("SELECT id FROM senses").fetchall() == [("new",)]


@pytest.mark.parametrize("kind", ["empty", "original", "partial"])
def test_rebuild_supports_early_dictionaries_and_empty_targets(dictionary, kind):
    path, _ = dictionary
    path.touch()
    if kind != "empty":
        with closing(sqlite3.connect(path)) as db, db:
            db.executescript(SCHEMA)
            db.execute("DROP TABLE usage_hints")
            db.execute("INSERT INTO senses VALUES('en0','en','term0','definition','')")
            if kind == "partial":
                db.execute("CREATE TABLE embeddings(sense PRIMARY KEY,vector)")
    build.rebuild(path)
    with closing(sqlite3.connect(path)) as db:
        assert db.execute("SELECT count(*) FROM embeddings").fetchone() == (6,)


@pytest.mark.parametrize(
    ("damage", "error"),
    [
        ("UPDATE embeddings SET vector=x'00' WHERE sense='ja2'", "384"),
        ("DELETE FROM usage_hints WHERE sense='en1'", "Missing usage hints for en1"),
    ],
)
def test_failed_publish_leaves_previous_file_and_valid_checkpoint(
    dictionary, monkeypatch, damage, error
):
    path, model = dictionary
    build.rebuild(path)
    before = path.read_bytes()

    def fail(db, k):
        db.execute(damage)
        validate(db, k)

    with monkeypatch.context() as m:
        m.setattr(build, "validate", fail)
        with pytest.raises(ValueError, match=error):
            build.rebuild(path)
    assert path.read_bytes() == before
    assert not list(path.parent.glob("*/next.sqlite"))
    build.rebuild(path)
    assert len(model.calls) == 3


def test_locked_destination_keeps_each_validated_stage(dictionary, monkeypatch):
    path, _ = dictionary
    build.rebuild(path)
    before = path.read_bytes()

    def locked(self, destination):
        assert destination == path
        raise PermissionError("file in use")

    monkeypatch.setattr(Path, "replace", locked)
    for count in (1, 2):
        with pytest.raises(PermissionError, match="Stop the service") as error:
            build.rebuild(path)
        saved = list(path.parent.glob(f"{path.stem}-pending-*/next.sqlite"))
        assert len(saved) == count
        assert any(str(item) in str(error.value) for item in saved)
        for item in saved:
            with closing(sqlite3.connect(item)) as db:
                validate(db, 20)
    assert path.read_bytes() == before


def test_cache_is_input_and_model_specific_and_repairs_only_damaged_rows(dictionary):
    path, model = dictionary
    build.rebuild(path)
    key = sha256(
        (
            "query-v1:"
            + EMBEDDER["model.onnx"][1]
            + EMBEDDER["tokenizer.json"][1]
            + "term1: definition"
        ).encode()
    ).hexdigest()
    with closing(sqlite3.connect(path.parent / "encoder-cache.sqlite")) as cache, cache:
        assert (
            cache.execute("UPDATE vectors SET vector=zeroblob(1536) WHERE key=?", (key,)).rowcount
            == 1
        )
    model.calls.clear()
    build.rebuild(path)
    build.rebuild(path)
    assert model.calls == ["term1: definition"]


def test_interrupted_batch_is_resumed_from_committed_checkpoint(tmp_path):
    class Interrupted(FakeEncoder):
        def embed(self, texts):
            if len(self.calls) >= 512:
                raise RuntimeError("cancel")
            return super().embed(texts)

    rows = [(str(i), f"term{i:03}", "sample") for i in range(513)]
    path = tmp_path / "cache.sqlite"
    with closing(sqlite3.connect(path)) as db, pytest.raises(RuntimeError, match="cancel"):
        encode(db, Interrupted(), rows)
    model = FakeEncoder()
    with closing(sqlite3.connect(path)) as db:
        result = encode(db, model, rows)
        assert model.calls == ["term512: sample"]
        assert result[512, 2] == 1
        assert db.execute("SELECT count(*) FROM vectors").fetchone() == (513,)
        encode(db, model, [("new", "term512", "changed")])
        assert model.calls[-1] == "term512: changed"
        assert cache_key("term512: sample") != cache_key("term512: changed")


def test_stored_score_and_better_distinct_spelling_are_checked():
    rows = [("a", "one", ""), ("b", "two", ""), ("c", "three", "")]
    vectors = np.array([[1.0, 0.0], [0.8, 0.6], [0.0, 1.0]], dtype=np.float32)
    with closing(sqlite3.connect(":memory:")) as db:
        db.execute("CREATE TABLE relations(source,target,kind,score)")
        db.execute("INSERT INTO relations VALUES('a','c','embedding',0.9)")
        with pytest.raises(ValueError, match="Stale"):
            check_sample(db, rows, vectors)
        db.execute("UPDATE relations SET score=0")
        with pytest.raises(ValueError, match="Missing better"):
            check_sample(db, rows, vectors)


def test_inflection_provenance_identifies_packaged_resources():
    rows = {name: (url, digest) for name, url, digest in build.inflection_resources()}
    assert "lemminflect/infl_lu.csv.gz" in rows
    assert "lemminflect/lemma_overrides.csv" in rows
    assert all("/lemminflect/0.2.4/" in url and len(digest) == 64 for url, digest in rows.values())
