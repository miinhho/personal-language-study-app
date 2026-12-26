"""Measure full CLI result ranks, including senses outside the contrast pair."""

import argparse
import json
import subprocess
from pathlib import Path

from contrasts import PAIRS
from sources import DATA


def lookup(binary, lang, term, cue=None):
    args = [binary, "-lexicon", DATA / "lexicon.sqlite", "-lang", lang, "-lookup", term]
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


def evaluate(binary, lang, pairs):
    plain, ranked = [], []
    for term, first, cue_a, second, cue_b in pairs:
        baseline = lookup(binary, lang, term)
        for keyword, cue in ((first, cue_a), (second, cue_b)):
            (target,) = (
                key for key, s in baseline.items() if s["lemma"] == term and keyword in s["gloss"]
            )
            hits = lookup(binary, lang, term, cue)
            if hits.keys() != baseline.keys() or "cueScore" not in hits[target]:
                raise ValueError(f"Missing score or changed result set for {term} + {cue}")
            plain.append(list(baseline).index(target) + 1)
            ranked.append(list(hits).index(target) + 1)
            print(lang, term, cue, plain[-1], "->", ranked[-1])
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
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path, help="Path to the built Go service")
    binary = parser.parse_args().binary.resolve(strict=True)
    for lang, pairs in PAIRS.items():
        evaluate(binary, lang, pairs)
