"""Measure full CLI result ranks, including senses outside the contrast pair."""

import argparse
import json
import sqlite3
import subprocess
from contextlib import closing
from math import isfinite
from pathlib import Path

from study_pipeline.sources import DATA

from .contrasts import HELD_OUT, PAIRS


def lookup(binary, lang, term, cue=None, *, lexicon):
    args = [binary, "-lexicon", lexicon, "-lang", lang, "-lookup", term]
    if cue:
        args.extend(["-cue", cue])
    results = {}
    while True:
        page = json.loads(
            subprocess.check_output([*args, "-offset", str(len(results))], timeout=15)
        )
        for item in page or []:
            if item["id"] in results:
                raise ValueError(f"Duplicate result for {term}: {item['id']}")
            results[item["id"]] = item
        if not page or len(page) < 50:
            return results


def evaluate(binary, lang, pairs, *, strict=False, lexicon=None):
    lexicon = lexicon or DATA / "lexicon.sqlite"
    plain, ranked = [], []
    for term, first, cue_a, second, cue_b in pairs:
        baseline = lookup(binary, lang, term, lexicon=lexicon)
        for keyword, cue in ((first, cue_a), (second, cue_b)):
            matches = [
                key for key, s in baseline.items() if s["lemma"] == term and keyword in s["gloss"]
            ]
            if len(matches) != 1:
                raise ValueError(f"Expected one {term} sense for {keyword}, got {len(matches)}")
            target = matches[0]
            hits = lookup(binary, lang, term, cue, lexicon=lexicon)
            if hits.keys() != baseline.keys() or any(
                item.get("cueScore") is None for item in hits.values()
            ):
                raise ValueError(f"Missing score or changed result set for {term} + {cue}")
            scores = [item["cueScore"] for item in hits.values()]
            if not all(isfinite(s) and abs(s) <= 1.0001 for s in scores):
                raise ValueError(f"Invalid cue score for {term} + {cue}")
            expected = sorted(baseline, key=lambda sid: hits[sid]["cueScore"], reverse=True)
            if list(hits) != expected:
                raise ValueError(f"Unstable or out-of-order scores for {term} + {cue}")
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


def check(binary, *, strict=False, lexicon=None):
    # A partially embedded cue still produces a score, but over fewer meanings.
    path = (lexicon or DATA / "lexicon.sqlite").resolve(strict=True)
    with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
        if db.execute("""SELECT 1 FROM senses s LEFT JOIN embeddings e ON e.sense=s.id
                         WHERE e.sense IS NULL LIMIT 1""").fetchone():
            raise ValueError("Incomplete embeddings. Run python -m study_pipeline first.")
    for lang, pairs in PAIRS.items():
        print(lang, "reference")
        evaluate(binary, lang, pairs, strict=strict, lexicon=path)
        print(lang, "held-out")
        evaluate(binary, lang, HELD_OUT[lang], lexicon=path)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lexicon", type=Path, help="Read-only SQLite dictionary to evaluate")
    parser.add_argument("binary", type=Path, help="Path to the built Go service")
    parser.add_argument(
        "--strict",
        action="store_true",
        help="Require higher per-language reference mean reciprocal rank with cues",
    )
    args = parser.parse_args()
    check(args.binary.resolve(strict=True), strict=args.strict, lexicon=args.lexicon)
