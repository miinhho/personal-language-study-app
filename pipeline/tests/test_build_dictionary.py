import sqlite3
from contextlib import closing
from hashlib import sha256
from pathlib import Path

import numpy as np
import pytest

from study_pipeline import build, vectors
from study_pipeline.checkpoint import cache_key, checkpoint_path, encode, open_cache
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
            INSERT INTO senses(public_id,lang,lemma,gloss,reading) VALUES
                ('a','ja','私','I','わたし'),('b','ja','私','I','わたくし'),
                ('c','ja','私','private','わたくし');
            INSERT INTO usage_hints VALUES (1,'pronoun','',''),(2,'pronoun','formal','');
        """)
        assert vectors.sense_inputs(db, "ja") == [
            ("a", "私", "わたし: I"),
            ("b", "私", "わたくし formal: I"),
            ("c", "私", "private"),
        ]


@pytest.fixture
def dictionary(tmp_path, monkeypatch):
    def load(db, lang):
        db.executemany(
            "INSERT INTO senses(public_id,lang,lemma,gloss,reading) VALUES(?,?,?,'definition','')",
            [(f"{lang}{i}", lang, f"term{i}") for i in range(3)],
        )
        db.execute("INSERT INTO usage_hints SELECT id,'','','' FROM senses WHERE lang=?", (lang,))

        return 3

    fake = FakeEncoder()
    monkeypatch.setattr(build, "require_files", lambda files, reuse_only: None)
    monkeypatch.setattr(vectors, "Encoder", lambda **_: fake)
    monkeypatch.setattr(build, "import_sources", load)
    return tmp_path / "lexicon.sqlite", fake


def test_current_dictionary_needs_no_sources_cache_or_search(dictionary, monkeypatch):
    path, model = dictionary
    build.rebuild(path)
    # A complete publication is sufficient, even without the inference cache.
    assert not checkpoint_path(path).exists()
    original = path.stat()
    monkeypatch.setattr(build, "import_sources", lambda *_: pytest.fail("reimport"))
    monkeypatch.setattr(build, "edges", lambda *_: pytest.fail("graph rebuilt"))
    build.rebuild(path)
    assert path.stat().st_ino == original.st_ino and path.stat().st_mtime_ns == original.st_mtime_ns
    assert not checkpoint_path(path).exists()
    assert model.calls == [f"term{i}: definition" for i in range(3)]
    with closing(sqlite3.connect(path)) as db:
        assert db.execute("SELECT count(*) FROM embeddings").fetchone() == (6,)
        assert db.execute("SELECT count(*) FROM relations").fetchone() == (12,)
        assert dict(db.execute("SELECT name,sha256 FROM provenance")) == {
            name: digest for name, (_, digest) in (DICTIONARIES | EMBEDDER).items()
        }
        # A dictionary-only sense must fail even if no edges refer to it.
        db.execute(
            "INSERT INTO senses(public_id,lang,lemma,gloss,reading) VALUES('extra','en','term9','new','')"
        )
        with pytest.raises(ValueError, match="Incomplete embeddings"):
            validate(db, 20)


def test_external_edit_cannot_be_mistaken_for_a_current_dictionary(dictionary):
    path, _ = dictionary
    build.rebuild(path)
    with closing(sqlite3.connect(path)) as db, db:
        db.execute("UPDATE senses SET gloss='different' WHERE public_id='ja0'")
    before = path.read_bytes()
    with pytest.raises(ValueError, match="Dictionary content changed"):
        build.rebuild(path)
    assert path.read_bytes() == before


@pytest.mark.parametrize("kind", ["foreign", "mixed", "cache"])
def test_rebuild_never_modifies_another_database(dictionary, kind):
    path, model = dictionary
    target = checkpoint_path(path) if kind == "cache" else path
    with closing(sqlite3.connect(target)) as db, db:
        if kind == "mixed":
            db.executescript(SCHEMA)
            db.execute(
                "INSERT INTO senses(public_id,lang,lemma,gloss,reading) VALUES('en0','en','term0','definition','')"
            )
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
                db.execute(
                    "INSERT INTO senses(public_id,lang,lemma,gloss,reading) VALUES('new','en','term','definition','')"
                )

    monkeypatch.setattr(build, "build_staged", concurrent_change)
    error = "Dictionary changed"
    with pytest.raises(ValueError, match=error):
        build.rebuild(path)
    with closing(sqlite3.connect(path)) as db:
        if foreign:
            assert db.execute("SELECT text FROM notes").fetchall() == [("keep",)]
        else:
            assert db.execute("SELECT public_id FROM senses").fetchall() == [("new",)]


@pytest.mark.parametrize(
    ("damage", "error"),
    [
        (
            "UPDATE embeddings SET vector=zeroblob(768) WHERE sense=(SELECT id FROM senses WHERE public_id='ja2')",
            "unnormalized",
        ),
        (
            "DELETE FROM usage_hints WHERE sense=(SELECT id FROM senses WHERE public_id='en1')",
            "Missing usage hints for en1",
        ),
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
            build.rebuild(path, language="ja")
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

    replace = Path.replace
    monkeypatch.setattr(Path, "replace", locked)
    for count in (1, 2):
        with pytest.raises(PermissionError, match="Stop the service") as error:
            build.rebuild(path, language="en")
        saved = list(path.parent.glob(f"{path.stem}-pending-*/next.sqlite"))
        assert len(saved) == count
        assert any(str(item) in str(error.value) for item in saved)
        for item in saved:
            with closing(sqlite3.connect(item)) as db:
                validate(db, 20)
    assert path.read_bytes() == before
    monkeypatch.setattr(Path, "replace", replace)
    build.rebuild(path, publish=saved[0])
    assert not saved[0].exists()
    installed = path.read_bytes()
    with pytest.raises(ValueError, match="Dictionary changed"):
        build.rebuild(path, publish=saved[1])
    assert path.read_bytes() == installed and saved[1].is_file()


def test_cache_is_input_and_model_specific_and_repairs_only_damaged_rows(dictionary):
    path, model = dictionary
    stage = path.with_suffix(".next.sqlite")
    build.rebuild(path, stage=stage)
    assert not path.exists()
    stage.unlink()
    key = sha256(
        (
            "query-v1:"
            + EMBEDDER["model.onnx"][1]
            + EMBEDDER["tokenizer.json"][1]
            + "term1: definition"
        ).encode()
    ).hexdigest()
    with closing(sqlite3.connect(checkpoint_path(path))) as cache, cache:
        assert (
            cache.execute(
                "UPDATE vectors SET vector=(SELECT vector FROM vectors WHERE key=?) WHERE key=?",
                (cache_key("term2: definition"), key),
            ).rowcount
            == 1
        )
    model.calls.clear()
    build.rebuild(path)
    assert not checkpoint_path(path).exists()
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
        assert np.frombuffer(result[512], dtype="<f2")[2] == 1
        assert db.execute("SELECT count(*) FROM vectors").fetchone() == (513,)
        encode(db, model, [("new", "term512", "changed")])
        assert model.calls[-1] == "term512: changed"
        assert cache_key("term512: sample") != cache_key("term512: changed")


def test_stored_score_and_better_distinct_spelling_are_checked():
    rows = [("a", "one", ""), ("b", "two", ""), ("c", "three", "")]
    vectors = np.array([[1.0, 0.0], [0.8, 0.6], [0.0, 1.0]], dtype=np.float32)
    with closing(sqlite3.connect(":memory:")) as db:
        db.execute("CREATE TABLE relations(source,target,kind,score_scaled)")
        db.execute("CREATE TABLE relation_kinds(id,name)")
        db.execute("INSERT INTO relation_kinds VALUES(1,'embedding')")
        db.execute("INSERT INTO relations VALUES('a','c',1,0.9*16777216)")
        with pytest.raises(ValueError, match="Stale"):
            check_sample(db, rows, vectors)
        db.execute("UPDATE relations SET score_scaled=0")
        with pytest.raises(ValueError, match="Missing better"):
            check_sample(db, rows, vectors)


def test_inflection_provenance_identifies_packaged_resources():
    rows = {name: (url, digest) for name, url, digest in build.inflection_resources()}
    assert "lemminflect/infl_lu.csv.gz" in rows
    assert "lemminflect/lemma_overrides.csv" in rows
    assert all("/lemminflect/0.2.4/" in url and len(digest) == 64 for url, digest in rows.values())


def test_forms_only_change_reuses_both_graphs_and_preserves_other_language(dictionary, monkeypatch):
    path, model = dictionary
    original = build.import_sources

    def initial(db, lang):
        n = original(db, lang)
        db.execute(
            "INSERT INTO forms VALUES('shared','',(SELECT id FROM senses WHERE public_id=?),0)",
            (lang + "0",),
        )
        db.execute(
            "INSERT INTO forms VALUES('variant','',(SELECT id FROM senses WHERE public_id=?),1)",
            (lang + "1",),
        )
        return n

    monkeypatch.setattr(build, "import_sources", initial)
    build.rebuild(path)
    model.calls.clear()

    def refresh(db, lang):
        assert lang == "en"
        n = original(db, lang)
        db.execute("INSERT INTO forms VALUES ('renewed','',1,0)")
        db.execute("INSERT INTO forms VALUES ('variant','',2,2)")
        return n

    monkeypatch.setattr(build, "import_sources", refresh)
    monkeypatch.setattr(vectors, "encode", lambda *_: pytest.fail("unnecessary re-encoding"))
    build.rebuild(path, language="en", reuse_only=True)
    with closing(sqlite3.connect(path)) as db:
        assert db.execute(
            "SELECT f.lemma,s.public_id,f.ordinal FROM forms f JOIN senses s ON s.id=f.sense ORDER BY f.lemma,s.public_id"
        ).fetchall() == [
            ("renewed", "en0", 0),
            ("shared", "ja0", 0),
            ("variant", "en1", 2),
            ("variant", "ja1", 1),
        ]
        assert db.execute(
            "SELECT count(*) FROM relations WHERE source=(SELECT id FROM senses WHERE public_id='ja0')"
        ).fetchone() == (2,)
    assert not model.calls


@pytest.fixture
def compactions(monkeypatch):
    paths = []
    connect = sqlite3.connect

    def traced(path, **kwargs):
        db = connect(path, **kwargs)

        def record(sql):
            if sql.strip().upper() == "VACUUM":
                paths.append(str(path))

        db.set_trace_callback(record)
        return db

    monkeypatch.setattr(sqlite3, "connect", traced)
    return paths


def test_compact_once_per_graph_build_before_publication(dictionary, compactions):
    path, _ = dictionary
    build.rebuild(path)
    assert len(compactions) == 1 and compactions[0].endswith("/next.sqlite")
    compactions.clear()
    build.rebuild(path, language="en", reuse_only=True)
    build.rebuild(path)
    assert not compactions


def test_failed_compaction_preserves_publication_and_checkpoint(dictionary, monkeypatch):
    path, model = dictionary
    build.rebuild(path)
    original = path.read_bytes()
    monkeypatch.setitem(EMBEDDER, "model.onnx", ("replacement", "1" * 64))
    connect = sqlite3.connect

    class FullDisk(sqlite3.Connection):
        def execute(self, sql, *args):
            if sql == "VACUUM":
                raise sqlite3.OperationalError("disk full")
            return super().execute(sql, *args)

    with monkeypatch.context() as m:
        m.setattr(sqlite3, "connect", lambda *a, **kw: connect(*a, **kw, factory=FullDisk))
        with pytest.raises(sqlite3.OperationalError, match="disk full"):
            build.rebuild(path)
    assert path.read_bytes() == original and checkpoint_path(path).exists()
    model.calls.clear()
    build.rebuild(path)
    assert not model.calls and not checkpoint_path(path).exists()


def test_changed_source_refreshes_whole_affected_neighborhood_only(
    dictionary, monkeypatch, compactions
):
    path, model = dictionary
    build.rebuild(path)
    before = path.read_bytes()
    model.calls.clear()
    original = build.import_sources
    search = build.edges
    searched = []

    def refresh(db, lang):
        assert lang == "en"
        n = original(db, lang)
        db.execute(
            "INSERT INTO senses(public_id,lang,lemma,gloss,reading) VALUES ('extra','en','term3','new','')"
        )
        db.execute("INSERT INTO usage_hints VALUES (last_insert_rowid(),'','','')")
        return n + 1

    def track(rows, vectors, k):
        searched.append({row[1] for row in rows})
        return search(rows, vectors, k)

    monkeypatch.setattr(build, "edges", track)
    monkeypatch.setattr(build, "import_sources", refresh)
    monkeypatch.setitem(DICTIONARIES, "scowl-pre.txt", ("release", "new"))
    with pytest.raises(ValueError, match="Refresh both"):
        build.rebuild(path, language="ja")
    with pytest.raises(ValueError, match="neighbor search"):
        build.rebuild(path, reuse_only=True)
    assert not model.calls and not searched and path.read_bytes() == before
    compactions.clear()
    build.rebuild(path)
    assert len(compactions) == 1
    assert model.calls == ["term3: new"]
    assert searched == [{"term0", "term1", "term2", "term3"}]
    with closing(sqlite3.connect(path)) as db:
        assert db.execute(
            "SELECT count(*) FROM relations WHERE target=(SELECT id FROM senses WHERE public_id='extra')"
        ).fetchone() == (3,)


def test_search_policy_change_does_not_reimport_or_encode(dictionary, monkeypatch):
    path, model = dictionary
    build.rebuild(path)
    before = path.read_bytes()
    model.calls.clear()
    monkeypatch.setattr(build, "DEFAULT_K", 1)
    monkeypatch.setattr(build, "import_sources", lambda *_: pytest.fail("reimport"))
    with pytest.raises(ValueError, match="neighbor search"):
        build.rebuild(path, reuse_only=True)
    assert path.read_bytes() == before
    build.rebuild(path)
    assert not model.calls
    with closing(sqlite3.connect(path)) as db:
        assert db.execute("SELECT count(*) FROM relations").fetchone() == (6,)


def test_encoder_change_invalidates_cached_vectors_and_refuses_partial_refresh(
    dictionary, monkeypatch
):
    path, model = dictionary
    build.rebuild(path)
    model.calls.clear()
    monkeypatch.setitem(EMBEDDER, "tokenizer.json", ("new", "0" * 64))
    with pytest.raises(ValueError, match="Refresh both"):
        build.rebuild(path, language="en")
    build.rebuild(path)
    assert model.calls == [f"term{i}: definition" for i in range(3)]
    with closing(sqlite3.connect(path)) as db:
        assert (
            db.execute("SELECT url,sha256 FROM provenance WHERE name='tokenizer.json'").fetchone()
            == EMBEDDER["tokenizer.json"]
        )


@pytest.mark.parametrize("empty", [True, False])
def test_unmarked_database_is_not_a_cache(dictionary, empty):
    path, _ = dictionary
    cache = checkpoint_path(path)
    with closing(sqlite3.connect(cache)) as other:
        if not empty:
            other.execute("CREATE TABLE vectors(key TEXT PRIMARY KEY, vector BLOB, checksum BLOB)")
    before = cache.read_bytes()
    with pytest.raises(ValueError, match="Not a standalone encoder cache"):
        build.rebuild(path)
    assert not path.exists() and cache.read_bytes() == before


def test_inputs_changed_while_importing_cannot_publish(dictionary, monkeypatch):
    path, _ = dictionary
    build.rebuild(path)
    original = path.read_bytes()
    load = build.import_sources

    def change_inputs(db, lang):
        count = load(db, lang)
        monkeypatch.setitem(DICTIONARIES, "scowl-pre.txt", ("updated", "new"))
        return count

    monkeypatch.setattr(build, "import_sources", change_inputs)
    with pytest.raises(ValueError, match="Build inputs changed"):
        build.rebuild(path, language="en", reuse_only=True)
    assert path.read_bytes() == original


def test_interrupted_cache_initialization_does_not_block_recovery(dictionary):
    path, model = dictionary
    cache = checkpoint_path(path)
    with open_cache(cache):
        pass
    build.rebuild(path)
    assert len(model.calls) == 3 and not cache.exists()


def test_checkpoint_survives_staging_and_windows_rollback_until_commit(dictionary):
    path, model = dictionary
    stage = path.with_suffix(".next.sqlite")
    cache = checkpoint_path(path)
    build.rebuild(path, stage=stage)
    original = cache.read_bytes()
    model.calls.clear()
    build.rebuild(path, publish=stage, defer_cleanup=True)
    build.rebuild(path, reuse_only=True)
    assert cache.read_bytes() == original
    path.unlink()  # Uninstall the first publication as a failed Windows restart would.
    build.rebuild(path, stage=stage)
    assert not model.calls
    build.rebuild(path, publish=stage, defer_cleanup=True)
    build.rebuild(path, finish=True)
    build.rebuild(path, finish=True)
    assert path.exists() and not cache.exists()


def test_publication_never_discards_another_builds_checkpoint(dictionary):
    path, model = dictionary
    stage = path.with_suffix(".next.sqlite")
    cache = checkpoint_path(path)
    build.rebuild(path, stage=stage)
    with open_cache(cache) as db:
        encode(db, model, [("later", "term7", "unpublished")])
    other = cache.read_bytes()
    build.rebuild(path, publish=stage)
    assert path.exists() and cache.read_bytes() == other


def test_new_homograph_changes_prior_encoder_input_and_only_misses_are_saved(
    dictionary, monkeypatch
):
    path, model = dictionary
    build.rebuild(path)
    model.calls.clear()
    original = build.import_sources

    def homograph(db, lang):
        count = original(db, lang)
        db.execute(
            "INSERT INTO senses(public_id,lang,lemma,gloss,reading) VALUES ('variant','ja','term1','definition','B')"
        )
        db.execute("INSERT INTO usage_hints VALUES(last_insert_rowid(),'','formal','')")
        return count + 1

    monkeypatch.setattr(build, "import_sources", homograph)
    stage = path.with_suffix(".next.sqlite")
    build.rebuild(path, language="ja", stage=stage)
    assert sorted(model.calls) == ["term1: : definition", "term1: B formal: definition"]
    with open_cache(checkpoint_path(path)) as db:
        assert db.execute("SELECT count(*),min(length(vector)) FROM vectors").fetchone() == (2, 768)
    build.rebuild(path, publish=stage)
    assert not checkpoint_path(path).exists()


def test_stage_is_exclusive_and_publication_rechecks_inputs(dictionary, monkeypatch):
    path, _ = dictionary
    stage = path.with_suffix(".next.sqlite")
    build.rebuild(path)
    original = path.read_bytes()
    build.rebuild(path, stage=stage, reuse_only=True)
    assert not stage.exists()
    build.rebuild(path, language="en", stage=stage, reuse_only=True)
    candidate = stage.read_bytes()
    with pytest.raises(ValueError, match="already exists"):
        build.rebuild(path, stage=stage)
    with monkeypatch.context() as m:
        m.setitem(DICTIONARIES, "scowl-pre.txt", ("release", "new"))
        with pytest.raises(ValueError, match="inputs changed"):
            build.rebuild(path, publish=stage)
    assert path.read_bytes() == original and stage.read_bytes() == candidate
    build.rebuild(path, publish=stage)
    assert path.read_bytes() == candidate and not stage.exists()


def test_incomplete_refresh_cannot_inherit_an_old_usage_hint(dictionary, monkeypatch):
    path, _ = dictionary
    build.rebuild(path)
    original = path.read_bytes()
    load = build.import_sources

    def incomplete(db, lang):
        n = load(db, lang)
        db.execute(
            "DELETE FROM usage_hints WHERE sense=(SELECT id FROM senses WHERE public_id='ja1')"
        )
        return n

    monkeypatch.setattr(build, "import_sources", incomplete)
    with pytest.raises(ValueError, match="Missing usage hints for ja1"):
        build.rebuild(path, language="ja", reuse_only=True)
    assert path.read_bytes() == original


def test_native_edges_use_public_ids_when_import_order_changes(dictionary, monkeypatch):
    path, _ = dictionary
    original = build.import_sources

    def load(db, lang):
        n = original(db, lang)
        db.execute("INSERT OR IGNORE INTO relation_kinds(name) VALUES(?)", (lang,))
        db.execute(
            """INSERT INTO relations
            SELECT a.id,b.id,k.id,16777216 FROM senses a,senses b,relation_kinds k
            WHERE a.public_id=? AND b.public_id=? AND k.name=?""",
            (lang + "0", lang + "1", lang),
        )
        return n

    monkeypatch.setattr(build, "import_sources", load)
    build.rebuild(path)

    def changed(db, lang):
        n = load(db, lang)
        db.execute("UPDATE relations SET target=(SELECT id FROM senses WHERE public_id='ja2')")
        return n

    monkeypatch.setattr(build, "import_sources", changed)
    build.rebuild(path, language="ja", reuse_only=True)
    with closing(sqlite3.connect(path)) as db:
        assert (
            db.execute("""SELECT a.public_id,b.public_id,k.name FROM relations r
            JOIN senses a ON a.id=r.source JOIN senses b ON b.id=r.target
            JOIN relation_kinds k ON k.id=r.kind WHERE k.name<>'embedding' ORDER BY k.name""").fetchall()
            == [("en0", "en1", "en"), ("ja0", "ja2", "ja")]
        )
