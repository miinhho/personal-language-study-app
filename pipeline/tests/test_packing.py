import sqlite3
from contextlib import closing

import pytest

from study_pipeline.lexicon import SCHEMA
from study_pipeline.packing import BY_LEMMA, PHYSICAL_TABLES, pack, validate_layout


@pytest.fixture
def staging(tmp_path):
    with closing(sqlite3.connect(tmp_path / "next.sqlite")) as db:
        db.executescript(SCHEMA)
        db.execute(BY_LEMMA)
        db.executescript("""
            INSERT INTO senses VALUES
                ('c','ja','生','unprocessed','なま'),
                ('a','ja','生','life','せい'),
                ('b','ja','人生','human life','じんせい');
            INSERT INTO forms VALUES
                ('生','せい','a',1),('生','なま','c',2),('なま','','c',0),
                ('生き','','a',-2),('生きられる','','a',-1);
            INSERT INTO relations VALUES
                ('a','b','embedding',0.75),('a','b','synonym',1.0),
                ('a','c','embedding',0.75),('c','a','contrast',-0.5);
        """)
        yield db


def test_published_lookups_keep_readings_ordinals_and_relation_ties(staging):
    aliases = staging.execute("SELECT * FROM forms ORDER BY lemma,reading,sense").fetchall()
    edges = staging.execute("SELECT * FROM relations ORDER BY source,target,kind").fetchall()
    pack(staging)
    validate_layout(staging)
    assert set(PHYSICAL_TABLES) == {
        name
        for (name,) in staging.execute("SELECT name FROM sqlite_schema WHERE type='table'")
        if name != "build_manifest"
    }
    assert staging.execute("SELECT * FROM forms ORDER BY lemma,reading,sense").fetchall() == aliases
    assert (
        staging.execute("SELECT * FROM relations ORDER BY source,target,kind").fetchall() == edges
    )
    assert staging.execute("""
        SELECT r.target,r.kind FROM relations r JOIN senses s ON s.id=r.target
        WHERE r.source='a' ORDER BY r.score DESC,s.id,r.kind LIMIT 2 OFFSET 1
    """).fetchall() == [("b", "embedding"), ("c", "embedding")]


@pytest.mark.parametrize(
    "statement",
    [
        "UPDATE relations SET target='absent' WHERE target='b'",
        "UPDATE forms SET sense='absent' WHERE sense='c'",
    ],
)
def test_packing_cannot_drop_unresolved_senses(staging, statement):
    with staging:
        staging.execute(statement)
    with pytest.raises(sqlite3.IntegrityError):
        pack(staging)
    assert not staging.in_transaction
    assert staging.execute("SELECT count(*) FROM relations").fetchone() == (4,)
    assert staging.execute("SELECT count(*) FROM forms").fetchone() == (5,)


def test_layout_rejects_changed_view_even_with_unchanged_physical_data(staging):
    pack(staging)
    staging.executescript("""
        DROP VIEW forms;
        CREATE VIEW forms AS
        SELECT lemma,reading,id AS sense,0 AS ordinal
        FROM aliases JOIN sense_keys ON sense=key;
    """)
    with pytest.raises(ValueError, match="layout"):
        validate_layout(staging)
