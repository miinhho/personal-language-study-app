"""Check a reproducible sample of persisted edges against the whole candidate pool."""

from study_pipeline.validation import check_sample, matrix


def check_graph(db, lang):
    rows = db.execute(
        """SELECT id,lemma,vector FROM embeddings JOIN senses ON id=sense
           WHERE lang=? ORDER BY id""",
        (lang,),
    ).fetchall()
    if not rows:
        raise ValueError(f"No {lang} embeddings")
    check_sample(db, rows, matrix([row[2] for row in rows]))
