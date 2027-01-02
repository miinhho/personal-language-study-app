"""Measure full CLI result ranks, including senses outside the contrast pair."""

import argparse
import sqlite3
from contextlib import closing
from math import isclose
from pathlib import Path

import numpy as np

from study_pipeline.sources import DATA
from study_pipeline.validation import is_compact, matrix

from .cli import lookup, related
from .contrasts import HELD_OUT, PAIRS


def candidates(db, lang, term):
    """Resolve the evaluation words from the artifact independently of Go paging."""
    forms = (term, term.lower() if lang == "en" else term)
    rows = db.execute(
        """SELECT id FROM senses WHERE lang=? AND lemma IN (?,?)
           UNION SELECT f.sense FROM forms f JOIN senses s ON s.id=f.sense
                 WHERE s.lang=? AND f.lemma IN (?,?)""",
        (lang, *forms, lang, *forms),
    )
    ids = {sid for (sid,) in rows}
    if not ids:
        raise ValueError(f"Missing dictionary entries for {lang} {term}")
    return {
        sid: db.execute(
            """SELECT lemma,gloss,reading,vector FROM senses
               JOIN embeddings ON sense=id WHERE id=?""",
            (sid,),
        ).fetchone()
        for sid in sorted(ids)
    }


def verify_results(term, entries, hits):
    if hits.keys() != entries.keys():
        raise ValueError(f"Candidate mismatch for {term}: {hits.keys() ^ entries.keys()}")
    for sid, item in hits.items():
        if (item["lemma"], item["gloss"], item.get("reading", "")) != entries[sid][:3]:
            raise ValueError(f"Incorrect dictionary contents for {term}: {sid}")


def compare_rank(lang, term, cue, target, old, hits):
    if hits.keys() != old.keys():
        raise ValueError(f"Changed candidates for {term} + {cue}")
    if list(old) != list(hits):
        before, after = list(old).index(target) + 1, list(hits).index(target) + 1
        print(lang, term, cue, "order changed, target rank", before, "->", after)
        if after > before:
            raise ValueError(f"Worse rank for {term} + {cue}: {before} -> {after}")


def compare_neighbors(binary, lang, target, previous, lexicon):
    neighbors = list(related(binary, lang, target, lexicon=previous))
    if not neighbors or neighbors != list(related(binary, lang, target, lexicon=lexicon)):
        raise ValueError(f"Missing or changed related results for {target}")


def evaluate(db, binary, lang, pairs, *, strict=False, lexicon, previous=None):
    plain, ranked = [], []
    compact = is_compact(db)
    for term, first, cue_a, second, cue_b in pairs:
        entries = candidates(db, lang, term)
        baseline = lookup(binary, lang, term, lexicon=lexicon)
        verify_results(term, entries, baseline)
        if previous:
            original = lookup(binary, lang, term, lexicon=previous)
            if list(original.items()) != list(baseline.items()):
                raise ValueError(f"Changed plain lookup for {term}")
        # Match Go's accumulator precision before normalizing half-precision inputs.
        vectors = matrix([entries[sid][3] for sid in baseline], compact=compact, dtype=np.float64)
        for keyword, cue in ((first, cue_a), (second, cue_b)):
            matches = [key for key, row in entries.items() if row[0] == term and keyword in row[1]]
            if len(matches) != 1:
                raise ValueError(f"Expected one {term} sense for {keyword}, got {len(matches)}")
            target = matches[0]
            hits = lookup(binary, lang, term, cue, lexicon=lexicon)
            verify_results(term, entries, hits)
            contexts = candidates(db, lang, cue)
            cues = matrix([row[3] for row in contexts.values()], compact=compact, dtype=np.float64)
            expected_scores = (vectors @ cues.T).max(axis=1)
            for sid, score in zip(baseline, expected_scores, strict=True):
                actual = hits[sid].get("cueScore")
                if actual is None or not isclose(actual, score, abs_tol=1e-9):
                    raise ValueError(f"Missing or incorrect score for {term} + {cue}: {sid}")
            expected = sorted(baseline, key=lambda sid: hits[sid]["cueScore"], reverse=True)
            if list(hits) != expected:
                raise ValueError(f"Unstable or out-of-order scores for {term} + {cue}")
            if previous:
                old = lookup(binary, lang, term, cue, lexicon=previous)
                compare_rank(lang, term, cue, target, old, hits)
                compare_neighbors(binary, lang, target, previous, lexicon)
            plain.append(list(baseline).index(target) + 1)
            ranked.append(list(hits).index(target) + 1)
            print(lang, term, cue, plain[-1], "->", ranked[-1])

    def mrr(ranks):
        return sum(1 / rank for rank in ranks) / len(ranks)

    for name, ranks in (("plain", plain), ("cue", ranked)):
        print(
            lang,
            name,
            "top 1",
            ranks.count(1),
            "top 5",
            sum(r <= 5 for r in ranks),
            "of",
            len(ranks),
            "MRR",
            round(mrr(ranks), 4),
        )
    if strict and mrr(ranked) <= mrr(plain) + 1e-9:
        raise ValueError(f"{lang} cue MRR did not improve on plain lookup")


def check_forms(binary, lexicon, previous=None):
    """Use independent surface expectations to detect stale artifacts, even if Go agrees."""
    # A derived alias may coincide with a genuine independent lemma.
    # Demand and forbid links on a per-lemma basis, never by spelling alone.
    cases = (
        # language, surface, required lemma, forbidden lemma
        ("en", "cossets", "cosset", None),
        ("en", "empanels", "empanel", None),
        ("ja", "預け", "預ける", None),
        ("ja", "食べ", "食べる", None),
        ("ja", "し", "する", None),
        ("ja", "開けたい", "開ける", "開く"),
        ("ja", "読めたら", "読む", None),
        ("ja", "急いで", "急ぐ", None),
        ("ja", "さ", None, "覚ます"),
        ("ja", "す", None, "済ます"),
        ("ja", "だ", None, "騙す"),
        ("ja", "読めたい", None, "読む"),
        ("ja", "話せましょう", None, "話す"),
    )
    errors = []
    for lang, surface, required, forbidden in cases:
        hits = lookup(binary, lang, surface, lexicon=lexicon)
        if previous:
            original = lookup(binary, lang, surface, lexicon=previous)
            if list(original.items()) != list(hits.items()):
                errors.append(f"changed surface results: {surface}")
        lemmas = {item["lemma"] for item in hits.values()}
        if required and required not in lemmas:
            errors.append(f"missing: {surface} -> {required}")
        if forbidden and forbidden in lemmas:
            errors.append(f"spurious: {surface} -> {forbidden}")
    print("CLI surface checks:", len(cases), "queries,", len(errors), "incorrect links")
    if errors:
        raise ValueError("\n".join(errors))


def check(binary, *, strict=False, lexicon=None, baseline=None):
    # A partially embedded cue still produces a score, but over fewer meanings.
    path = (lexicon or DATA / "lexicon.sqlite").resolve(strict=True)
    if baseline and path.samefile(baseline):
        raise ValueError("Choose a separate dictionary for the baseline")
    with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
        if db.execute("""SELECT 1 FROM senses s LEFT JOIN embeddings e ON e.sense=s.id
                         WHERE e.sense IS NULL LIMIT 1""").fetchone():
            raise ValueError("Incomplete embeddings. Run python -m study_pipeline first.")
        for lang, pairs in PAIRS.items():
            for split, cases in (("reference", pairs), ("held-out", HELD_OUT[lang])):
                print(lang, split)
                evaluate(db, binary, lang, cases, strict=strict, lexicon=path, previous=baseline)
    if strict:
        check_forms(binary, path, baseline)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lexicon", type=Path, help="Read-only SQLite dictionary to evaluate")
    parser.add_argument(
        "--baseline", type=Path, help="Compare ranks and neighbors with a prior dictionary"
    )
    parser.add_argument("binary", type=Path, help="Path to the built Go service")
    parser.add_argument(
        "--strict",
        action="store_true",
        help="Check inflections and require higher cue MRR in each language and split",
    )
    args = parser.parse_args()
    check(
        args.binary.resolve(strict=True),
        strict=args.strict,
        lexicon=args.lexicon,
        baseline=args.baseline,
    )
