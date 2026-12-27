"""Small invented paradigms exercise the reader even without a dictionary cache."""

from io import StringIO

import pytest

from study_pipeline.morphology import japanese


def tables(*rows):
    positions = StringIO("id\tkw\n71\tv-test\n19\tn\n")
    conjugations = StringIO("pos\tconj\tneg\tfml\tstem\tokuri\teuphr\teuphk\n" + "\n".join(rows))
    return japanese.read_tables(positions, conjugations)


def test_source_id_and_stem_changes_drive_lookup(monkeypatch):
    rules = tables(
        "71\t1\tf\tf\t1\tる\tあ\t",
        "71\t2\tf\tf\t1\tた\tう\t",
        "71\t3\tf\tf\t1\tて\tい\t乙",
        "71\t3\tf\tt\t1\tまして\tい\t",
        "19\t1\tf\tf\t0\tだ\t\t",
    )
    monkeypatch.setattr(japanese, "paradigms", lambda: rules)
    assert japanese.conjugate("あある", ["v-test"]).direct == {
        "あうた",
        "あうたら",
        "あいて",
        "あいている",
        "あいてる",
    }
    assert japanese.conjugate("甲る", ["v-test"], auxiliary=True).direct == {
        "甲た",
        "甲たら",
        "乙て",
    }
    assert japanese.conjugate("甲る", ["v-other", "n"]) == (set(), set(), set())
    assert japanese.conjugate("甲う", ["v-test"]) == (set(), set(), set())


def test_table_without_citation_form_is_rejected():
    with pytest.raises(ValueError, match="citation"):
        tables("71\t2\tf\tf\t1\tた\t\t")
