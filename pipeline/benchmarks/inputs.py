"""Compare E5 input choices on pairs of meanings, independently of the saved graph."""

import sqlite3
from contextlib import closing
from itertools import batched

import numpy as np

from evaluation.contrasts import HELD_OUT, PAIRS
from study_pipeline.encoder import BATCH, Encoder
from study_pipeline.sources import DATA, EMBEDDER, prepare


def examples(db, lang, pairs):
    def senses(term):
        rows = db.execute(
            "SELECT lemma,gloss FROM senses WHERE lang=? AND lemma=? ORDER BY public_id",
            (lang, term),
        ).fetchall()
        if not rows:
            raise ValueError(f"Missing {lang} term {term}")
        return rows

    for word, first, cue_a, second, cue_b in pairs:
        choices = senses(word)
        (a,) = [r for r in choices if first in r[1]]
        (b,) = [r for r in choices if second in r[1]]
        yield a, b, senses(cue_a)
        yield b, a, senses(cue_b)


def compare(model, cases, render):
    texts = {render(row) for a, b, cues in cases for row in (a, b, *cues)}
    vectors = {}
    for batch in batched(sorted(texts, key=lambda s: (len(s), s)), BATCH):
        vectors.update(zip(batch, model.embed(list(batch)), strict=True))
    wins = ties = 0
    for a, b, cues in cases:
        context = np.stack([vectors[render(c)] for c in cues])
        delta = (context @ vectors[render(a)]).max() - (context @ vectors[render(b)]).max()
        wins += int(delta > 1e-6)
        ties += int(abs(delta) <= 1e-6)
    return wins, ties


if __name__ == "__main__":
    prepare(EMBEDDER)
    model = Encoder()
    path = (DATA / "lexicon.sqlite").as_uri() + "?mode=ro"
    with closing(sqlite3.connect(path, uri=True)) as db:
        for split, groups in (("reference", PAIRS), ("held-out", HELD_OUT)):
            for lang, pairs in groups.items():
                cases = list(examples(db, lang, pairs))
                for name, render in (
                    ("lemma", lambda row: row[0]),
                    ("gloss", lambda row: row[1]),
                    ("both", ": ".join),
                ):
                    wins, ties = compare(model, cases, render)
                    print(split, lang, name, wins, "of", len(cases), "ties", ties)
