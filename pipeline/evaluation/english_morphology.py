"""Report UD lemma coverage separately from sense-level inflection regressions."""

import argparse
import gzip
import sqlite3
from collections import Counter
from contextlib import closing
from pathlib import Path
from xml.etree.ElementTree import iterparse

from study_pipeline.lexicon import key
from study_pipeline.sources import DATA, DICTIONARIES, prepare, verify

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

# Evaluation only. These ordinary past forms apply to every verb sense of
# the respective lemma, so a surviving single alias is not sufficient.
SHARED = (
    ("go", "went"),
    ("see", "saw"),
    ("write", "wrote"),
    ("speak", "spoke"),
    ("meet", "met"),
    ("teach", "taught"),
    ("take", "took"),
    ("watch", "watched"),
    ("sell", "sold"),
    ("give", "gave"),
    ("pay", "paid"),
    ("stand", "stood"),
)

# Contrast different paradigms of the same spelling and part of speech.
# Each gloss fragment must select a unique sense in the pinned edition.
# These are targeted regressions, not independent corpus accuracy estimates.
CONTRASTS = (
    ("lie", "tell an untruth", "lied", "reclining position", "lay"),
    ("fly", "hit a fly", "flied", "operate an airplane", "flew"),
    ("hang", "kill by hanging", "hanged", "be suspended or hanging", "hung"),
    ("ring", "attach a ring", "ringed", "make (bells) ring", "rang"),
)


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


def verb_inventory(stream, lemmas):
    """Count each target verb in the source, including senses absent from SQLite."""
    expected = {lemma: set() for lemma in lemmas}
    for _, entry in iterparse(stream):
        if entry.tag == "LexicalEntry":
            attrs = entry.find("Lemma").attrib
            lemma = attrs["writtenForm"]
            if lemma in expected and attrs["partOfSpeech"] == "v":
                expected[lemma].update(key("en", s.attrib["id"]) for s in entry.findall("Sense"))
            entry.clear()
        elif entry.tag == "Synset":
            entry.clear()
    return expected


def sense_links(db, inventory, *, shared=SHARED, contrasts=CONTRASTS):
    """Check required and forbidden links separately, even with a perfect lemma hit."""
    results = Counter()
    errors = []

    def verbs(lemma):
        rows = db.execute(
            """SELECT public_id,gloss FROM senses JOIN usage_hints ON sense=id
               WHERE lang='en' AND part_of_speech='verb' AND lemma=?""",
            (lemma,),
        ).fetchall()
        if len(inventory[lemma]) < 2 or {sid for sid, _ in rows} != inventory[lemma]:
            raise ValueError(f"Missing or changed verb senses for {lemma}")
        return rows

    def check(sid, surface, required):
        present = (
            db.execute(
                """SELECT 1 FROM forms JOIN senses ON id=sense
                   WHERE forms.lemma=? AND public_id=? LIMIT 1""",
                (surface, sid),
            ).fetchone()
            is not None
        )
        group = "required" if required else "forbidden"
        results[group] += 1
        if present != required:
            failure = "missing" if required else "spurious"
            results[failure] += 1
            errors.append(f"{failure}: {surface} -> {sid}")

    for lemma, surface in shared:
        for sid, _ in verbs(lemma):
            check(sid, surface, True)
    for lemma, left, a, right, b in contrasts:
        rows = verbs(lemma)
        for fragment, wanted, wrong in ((left, a, b), (right, b, a)):
            hits = [sid for sid, gloss in rows if fragment in gloss]
            if len(hits) != 1:
                raise ValueError(f"Ambiguous or missing selector: {lemma} / {fragment}")
            check(hits[0], wanted, True)
            check(hits[0], wrong, False)
    return results, errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dictionary", nargs="?", type=Path, default=DATA / "lexicon.sqlite")
    parser.add_argument("--split", choices=_DIGESTS, default="test")
    args = parser.parse_args()
    filename = f"en_ewt-ud-{args.split}.conllu"
    prepare({filename: (_UD + filename, _DIGESTS[args.split])})
    with (DATA / filename).open(encoding="utf-8") as stream:
        counts = Counter(tokens(stream))
    source = DATA / "oewn.xml.gz"
    verify(source, DICTIONARIES[source.name][1])
    with gzip.open(source) as stream:
        inventory = verb_inventory(stream, [case[0] for case in (*SHARED, *CONTRASTS)])
    with closing(sqlite3.connect(args.dictionary.resolve().as_uri() + "?mode=ro", uri=True)) as db:
        results = evaluate(db, counts)
        links, errors = sense_links(db, inventory)
    results["total"] = sum(results.values(), Counter())
    print(f"UD {args.split}: lemma and part-of-speech coverage")
    for pos, row in results.items():
        print(
            f"{pos}: tokens {row['hit_tokens']}/{row['tokens']}, "
            f"types {row['hit_types']}/{row['types']}, "
            f"tokens with unknown lemma/POS {row['unknown_lemma_tokens']}"
        )
    print(
        f"Verb sense regressions: missing {links['missing']}/{links['required']} required, "
        f"spurious {links['spurious']}/{links['forbidden']} forbidden"
    )
    if errors:
        raise SystemExit("\n".join(errors))


if __name__ == "__main__":
    main()
