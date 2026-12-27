"""Build a local dictionary for the Go–Android relay contract test."""

import sqlite3
import sys
from contextlib import closing
from pathlib import Path

from study_pipeline.lexicon import SCHEMA


def create(path: Path):
    path.touch(exist_ok=False)
    with closing(sqlite3.connect(path)) as db, db:
        db.executescript(SCHEMA)
        db.executemany(
            "INSERT INTO senses VALUES(?,?,?,?,?)",
            [
                ("en:arrive", "en", "make it", "arrive in time", ""),
                ("ja:arrive", "ja", "間に合う", "be in time", "まにあう"),
                ("ja:hurry", "ja", "急ぐ", "hurry", "いそぐ"),
            ],
        )
        db.execute("INSERT INTO forms VALUES('急いで','いそいで','ja:hurry',0)")


if __name__ == "__main__":
    create(Path(sys.argv[1]))
