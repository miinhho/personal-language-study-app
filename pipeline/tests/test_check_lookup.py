import pytest

from evaluation import check_lookup

PAIRS = [("cold", "illness", "cough", "temperature", "ice")]


def test_strict_requires_better_ranking_across_all_senses(monkeypatch):
    hits = {
        k: {"lemma": "cold", "gloss": k, "cueScore": 1} for k in ("illness", "aloof", "temperature")
    }
    monkeypatch.setattr(check_lookup, "lookup", lambda *_: hits)
    check_lookup.evaluate(None, "en", PAIRS)
    with pytest.raises(ValueError, match="MRR"):
        check_lookup.evaluate(None, "en", PAIRS, strict=True)

    def reordered(binary, lang, term, cue=None):
        return dict(reversed(hits.items())) if cue == "ice" else hits

    monkeypatch.setattr(check_lookup, "lookup", reordered)
    check_lookup.evaluate(None, "en", PAIRS, strict=True)


def test_ambiguous_keyword_does_not_choose_first_hit(monkeypatch):
    hits = {k: {"lemma": "cold", "gloss": "illness"} for k in ("a", "b")}
    monkeypatch.setattr(check_lookup, "lookup", lambda *_: hits)
    with pytest.raises(ValueError, match="got 2"):
        check_lookup.evaluate(None, "en", PAIRS)
