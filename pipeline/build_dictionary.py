"""Publish a complete dictionary only after the bilingual quality checks pass."""

import sqlite3
from contextlib import closing
from pathlib import Path
from tempfile import TemporaryDirectory

import faiss

import lexicon
import neighbors
import quality
from sources import DATA


def rebuild(destination: Path, vocabulary: Path):
    lemmas = vocabulary.read_text(encoding="utf-8-sig").splitlines()
    destination.parent.mkdir(exist_ok=True, parents=True)
    with TemporaryDirectory(dir=destination.parent) as folder:
        staged = Path(folder) / "next.sqlite"
        lexicon.build(staged)
        with closing(sqlite3.connect(staged)) as db:
            missing = [
                term
                for term in lemmas
                if not db.execute(
                    """SELECT 1 FROM senses WHERE lang IN ('en','ja') AND lemma=?1
                       UNION ALL SELECT 1 FROM forms WHERE lemma=?1 AND ordinal>0 LIMIT 1""",
                    (term,),
                ).fetchone()
            ]
            if missing:
                raise ValueError(f"Missing vocabulary ({len(missing)}): {missing[:10]}")
            with db:
                neighbors.enrich(db, neighbors.Encoder(), lemmas, neighbors.DEFAULT_K)
            quality.check(db, neighbors.DEFAULT_K)
        staged.replace(destination)


if __name__ == "__main__":
    faiss.omp_set_num_threads(4)
    rebuild(DATA / "lexicon.sqlite", Path(__file__).with_name("everyday.txt"))
