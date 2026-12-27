"""Measure English lookup coverage against held-out UD English Web Treebank tokens."""

import argparse
import sqlite3
from collections import Counter
from contextlib import closing
from pathlib import Path

from study_pipeline.sources import DATA, prepare

# The corpus is evaluation-only. Never add these rows to the dictionary.
_UD = "https://raw.githubusercontent.com/UniversalDependencies/UD_English-EWT/r2.16/"
_DIGESTS = {
    "dev": "531a54ff90d6ab12201c5a50c3e78e6ddac4de69abc4bce5d275d3cd29efe2b6",
    "test": "e266e515a0a7547657ed3d90d9ba46487d6bd251f27ad4269d4e8a427c8555cd",
}
_TAGS = {
    "noun": {"NNS"},
    "verb": {"VBD", "VBG", "VBN", "VBP", "VBZ"},
    "adj": {"JJR", "JJS"},
    "adv": {"RBR", "RBS"},
}


def tokens(lines):
    """Exclude punctuation, multiword wrappers and unchanged spellings."""
    pos = {tag: name for name, tags in _TAGS.items() for tag in tags}
    for line in lines:
        if not line or not line[0].isdigit():
            continue
        index, surface, lemma, _, tag, *_ = line.split("\t")
        if not index.isdecimal() or tag not in pos:
            continue
        if not surface.isalpha() or not lemma.isalpha():
            continue
        if surface.lower() != lemma.lower():
            yield pos[tag], surface.lower(), lemma.lower()


def evaluate(db, counts):
    """Score by lemma and part of speech. This corpus does not label OEWN senses."""
    results = {pos: Counter() for pos in _TAGS}
    for (pos, surface, lemma), count in counts.items():
        valid = db.execute(
            """SELECT max(EXISTS(
                  SELECT 1 FROM forms f WHERE f.sense=s.id AND f.lemma=?))
               FROM senses s JOIN usage_hints h ON h.sense=s.id
               WHERE s.lang='en' AND s.lemma=? AND h.part_of_speech=?""",
            (surface, lemma, pos),
        ).fetchone()[0]
        row = results[pos]
        row["tokens"] += count
        row["types"] += 1
        if valid is None:
            row["unknown_lemma_tokens"] += count
        elif valid:
            row["hit_tokens"] += count
            row["hit_types"] += 1
    return results


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dictionary", nargs="?", type=Path, default=DATA / "lexicon.sqlite")
    parser.add_argument("--split", choices=_DIGESTS, default="test")
    args = parser.parse_args()
    filename = f"en_ewt-ud-{args.split}.conllu"
    prepare({filename: (_UD + filename, _DIGESTS[args.split])})
    with (DATA / filename).open(encoding="utf-8") as stream:
        counts = Counter(tokens(stream))
    with closing(sqlite3.connect(args.dictionary.resolve().as_uri() + "?mode=ro", uri=True)) as db:
        results = evaluate(db, counts)
    results["total"] = sum(results.values(), Counter())
    for pos, row in results.items():
        print(
            f"{pos}: tokens {row['hit_tokens']}/{row['tokens']}, "
            f"types {row['hit_types']}/{row['types']}, "
            f"tokens with unknown lemma/POS {row['unknown_lemma_tokens']}"
        )


if __name__ == "__main__":
    main()
