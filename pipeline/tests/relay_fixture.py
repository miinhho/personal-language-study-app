"""Build a local dictionary for the Go–Android relay contract test."""

import sqlite3
import sys
from contextlib import closing
from pathlib import Path

from study_pipeline.lexicon import SCHEMA


def create(path: Path):
    path.touch(exist_ok=False)
    with closing(sqlite3.connect(path)) as db, db:
        db.execute("PRAGMA foreign_keys=ON")
        db.executescript(SCHEMA)
        db.executemany(
            "INSERT INTO senses VALUES(?,?,?,?,?,?)",
            [
                (1, "en:arrive", "en", "make it", "arrive in time", ""),
                (2, "ja:arrive", "ja", "間に合う", "be in time", "まにあう"),
                (3, "ja:hurry", "ja", "急ぐ", "hurry", "いそぐ"),
                (4, "ja:send", "ja", "送る", "send", "おくる"),
            ],
        )
        db.executescript("""
            INSERT INTO forms VALUES
                ('送る','おくる',4,1),
                ('急ぐ','いそぐ',3,1), ('急いで','',3,0),
                ('間に合う','まにあう',2,1);
            INSERT INTO usage_hints VALUES
                (1,'verb','',''),
                (3,'Godan verb','',''), (2,'Godan verb','','');
        """)


if __name__ == "__main__":
    create(Path(sys.argv[1]))
