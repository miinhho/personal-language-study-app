"""Import JMdict senses, restricted readings, lookup forms and references."""

import sqlite3

import ijson

from .lexicon import ALIAS, DERIVED_ALIAS, STEM_ALIAS, add_relations, clean, insert_sense, key
from .morphology.japanese import lookup_forms


def variants(word, sense):
    def allows(restrictions, text):
        return "*" in restrictions or text in restrictions

    for kana in word["kana"]:
        reading = kana["text"]
        if not allows(sense["appliesToKana"], reading):
            continue
        if not word["kanji"] or not kana["appliesToKanji"]:
            # A no-kanji reading can stand alone even when the sense also
            # permits a particular spelling (e.g. JMdict entry 1339160).
            yield clean(reading), clean(reading)
        for kanji in word["kanji"]:
            lemma = kanji["text"]
            if allows(sense["appliesToKanji"], lemma) and allows(kana["appliesToKanji"], lemma):
                yield clean(lemma), clean(reading)


def japanese(db: sqlite3.Connection, stream, labels: dict[str, str]):
    count = 0
    links = []
    for word in ijson.items(stream, "words.item"):
        count += len(word["sense"])
        entry_tags = {tag for s in word["sense"] for tag in s.get("partOfSpeech", ())}
        for number, sense in enumerate(word["sense"], 1):
            forms = list(variants(word, sense))
            if not forms:
                raise ValueError(f"No valid reading for {word['id']} sense {number}")
            lemma, reading = forms[0]
            gloss = "; ".join(clean(g["text"]) for g in sense["gloss"] if g["lang"] == "eng")
            public_id = key("ja", f"{word['id']}:{number}:{gloss}")
            if "uk" in sense["misc"] and not any(k["common"] for k in word["kanji"]):
                # Common loanwords may have only a rare ateji as their written form.
                lemma = reading
                forms.append((lemma, reading))
            if sense["field"]:
                domain = ", ".join(labels[tag] for tag in sense["field"])
                gloss = f"[{domain}] {gloss}"
            sid = insert_sense(db, public_id, "ja", lemma, gloss, reading)
            db.executemany(
                "INSERT OR IGNORE INTO forms VALUES(?,?,?,?)",
                [(form, r, sid, number) for form, r in forms],
            )
            tags = sense.get("partOfSpeech", ())
            notes = [*sense["misc"], *sense.get("dialect", ()), *sense["field"]]
            db.execute(
                "INSERT INTO usage_hints VALUES(?,?,?,'')",
                (
                    sid,
                    ", ".join(labels.get(tag, tag) for tag in tags),
                    ", ".join(labels.get(tag, tag) for tag in notes),
                ),
            )
            lookup = lookup_forms(forms, tags, entry_tags)
            db.executemany(ALIAS, ((form, sid) for form in sorted(lookup.direct)))
            db.executemany(DERIVED_ALIAS, ((form, sid) for form in sorted(lookup.derived)))
            db.executemany(STEM_ALIAS, ((form, sid) for form in sorted(lookup.stems)))
            for kind in ("related", "antonym"):
                for ref in sense[kind]:
                    ordinal = ref[-1] if isinstance(ref[-1], int) else None
                    spelling = clean(ref[0])
                    kana = clean(ref[1]) if len(ref) > 1 and isinstance(ref[1], str) else None
                    links.append((sid, kind, spelling, kana, ordinal))

    add_relations(db, _edges(db, links))
    return count


def _edges(db, links):
    # Never attach ambiguous cross-references to an arbitrary sense.
    for sid, kind, spelling, kana, ordinal in links:
        targets = db.execute(
            """
            SELECT DISTINCT sense FROM forms WHERE lemma=? AND ordinal>0
                AND (? IS NULL OR reading=?) AND (? IS NULL OR ordinal=?) LIMIT 2
        """,
            (spelling, kana, kana, ordinal, ordinal),
        ).fetchall()
        if len(targets) == 1 and targets[0][0] != sid:
            yield sid, targets[0][0], kind
