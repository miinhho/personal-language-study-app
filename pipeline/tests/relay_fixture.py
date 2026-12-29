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
            "INSERT INTO senses VALUES(?,?,?,?,?)",
            [
                ("en:arrive", "en", "make it", "arrive in time", ""),
                ("ja:arrive", "ja", "間に合う", "be in time", "まにあう"),
                ("ja:hurry", "ja", "急ぐ", "hurry", "いそぐ"),
                ("ja:send", "ja", "送る", "send", "おくる"),
            ],
        )
        db.executescript("""
            INSERT INTO forms VALUES
                ('送る','おくる','ja:send',1),
                ('急ぐ','いそぐ','ja:hurry',1), ('急いで','','ja:hurry',0),
                ('間に合う','まにあう','ja:arrive',1);
            INSERT INTO usage_hints VALUES
                ('en:arrive','verb','',''),
                ('ja:hurry','Godan verb','',''), ('ja:arrive','Godan verb','','');
        """)


if __name__ == "__main__":
    create(Path(sys.argv[1]))
