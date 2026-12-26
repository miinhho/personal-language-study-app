"""Import JMdict senses, restricted readings, lookup forms and references."""

import sqlite3

import ijson

from .lexicon import ALIAS, DERIVED_ALIAS, EDGE, clean, key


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


# Dictionary ending, polite stem, negative stem, te-form ending, volitional ending.
GODAN = {
    "v5u": ("う", "い", "わ", "って", "おう"),
    "v5k": ("く", "き", "か", "いて", "こう"),
    "v5k-s": ("く", "き", "か", "って", "こう"),
    "v5g": ("ぐ", "ぎ", "が", "いで", "ごう"),
    "v5s": ("す", "し", "さ", "して", "そう"),
    "v5t": ("つ", "ち", "た", "って", "とう"),
    "v5n": ("ぬ", "に", "な", "んで", "のう"),
    "v5b": ("ぶ", "び", "ば", "んで", "ぼう"),
    "v5m": ("む", "み", "ま", "んで", "もう"),
    "v5r": ("る", "り", "ら", "って", "ろう"),
}

# The e-row stem takes ば in the affirmative conditional.
GODAN_CONDITIONAL = dict(zip("うくぐすつぬぶむる", "えけげせてねべめれ", strict=True))


def japanese_forms(word, tags):
    for tag in tags:
        if tag in GODAN:
            ending, polite, negative, te, wish = GODAN[tag]
            if not word.endswith(ending):
                continue
            stem = word[:-1]
            conditional = stem + GODAN_CONDITIONAL[ending] + "ば"
        elif tag in {"v5r-i", "v5aru"} and word.endswith("る"):
            stem = word[:-1]
            # ある has regular godan te/volitional forms but an irregular
            # negative. Honorific -aru verbs use -i before ます.
            polite = "い" if tag == "v5aru" else "り"
            negative, te, wish = "ら", "って", "ろう"
            conditional = stem + "れば"
        elif tag in {"v1", "v1-s"} and word.endswith("る"):
            stem, polite, negative, te, wish = word[:-1], "", "", "て", "よう"
            conditional = stem + "れば"
        elif tag == "vs":
            yield word + "する"
            stem, polite, negative, te, wish = word, "し", "し", "して", "しよう"
            conditional = stem + "すれば"
        elif tag in {"vs-i", "vs-s"} and word.endswith("する"):
            # Special suru verbs can mix suru and godan negative forms.
            # Generate their shared forms without guessing the negative.
            negative = None if tag == "vs-s" else "し"
            stem, polite, te, wish = word[:-2], "し", "して", "しよう"
            conditional = stem + "すれば"
        elif tag == "vs-i" and word in {"為る", "爲る"}:
            # The traditional spelling retains 為 in polite forms. The kana
            # reading supplies the ordinary する conjugations separately.
            for ending in ("ます", "ました", "ません", "ませんでした"):
                yield word[:-1] + ending
            continue
        elif tag == "vk" and word.endswith("来る"):
            stem, polite, negative, te, wish = word[:-1], "", "", "て", "よう"
            conditional = stem + "れば"
        elif tag == "vk" and word.endswith("くる"):
            stem, polite, negative, te, wish = word[:-2], "き", "こ", "きて", "こよう"
            conditional = stem + "くれば"
        elif tag == "adj-i" and word.endswith("い") and word != "いい":
            for ending in ("かった", "くて", "くない", "くなかった", "ければ"):
                yield word[:-1] + ending
            for past in ("かった", "くなかった"):
                yield word[:-1] + past + "ら"
            continue
        else:
            continue
        yield stem + wish
        yield stem + te
        yield conditional
        # たら attaches to the established past, including the voiced だ
        # ending of the corresponding て/で form.
        past = stem + te[:-1] + ("だ" if te.endswith("で") else "た")
        yield past
        yield past + "ら"
        if negative is not None and tag != "v5r-i" and word not in {"ある", "有る", "在る"}:
            yield stem + negative + "ない"
            yield stem + negative + "なかった"
            yield stem + negative + "なかったら"
        elif word == "ある":
            yield "ない"
            yield "なかった"
            yield "なかったら"
        for ending in ("ます", "ました", "ません", "ませんでした"):
            yield stem + polite + ending
        # Desire uses the continuative stem, which differs from the polite
        # stem of honorific -aru verbs (くださりたい, not くださいたい).
        yield stem + ("り" if tag == "v5aru" else polite) + "たい"
        # Existential ある/いる are stative. Avoid generating progressive
        # forms for those entries as if they had the same sense.
        if tag != "v5r-i" and word not in {"いる", "居る"}:
            yield stem + te + "いる"
            yield stem + te + "る"


def japanese_potentials(word, tags):
    # Regular godan potentials become ichidan verbs. Keep these derived forms
    # separate from direct inflections and independently authored senses.
    for tag in tags:
        if tag not in GODAN:
            continue
        ending = GODAN[tag][0]
        if not word.endswith(ending):
            continue
        potential = word[:-1] + GODAN_CONDITIONAL[ending] + "る"
        yield potential
        yield from japanese_forms(potential, ("v1",))


def japanese(db: sqlite3.Connection, stream, labels: dict[str, str]):
    count = 0
    links = []
    for word in ijson.items(stream, "words.item"):
        count += len(word["sense"])
        for number, sense in enumerate(word["sense"], 1):
            forms = list(variants(word, sense))
            if not forms:
                raise ValueError(f"No valid reading for {word['id']} sense {number}")
            lemma, reading = forms[0]
            gloss = "; ".join(clean(g["text"]) for g in sense["gloss"] if g["lang"] == "eng")
            sid = key("ja", f"{word['id']}:{number}:{gloss}")
            if "uk" in sense["misc"] and not any(k["common"] for k in word["kanji"]):
                # Common loanwords may have only a rare ateji as their written form.
                lemma = reading
                forms.append((lemma, reading))
            if sense["field"]:
                domain = ", ".join(labels[tag] for tag in sense["field"])
                gloss = f"[{domain}] {gloss}"
            db.execute("INSERT INTO senses VALUES(?,'ja',?,?,?)", (sid, lemma, gloss, reading))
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
            aliases = {r for form, r in forms if r != form}
            derived = set()
            for form, reading in forms:
                aliases.update(japanese_forms(form, tags))
                derived.update(japanese_potentials(form, tags))
                if reading != form:
                    aliases.update(japanese_forms(reading, tags))
                    derived.update(japanese_potentials(reading, tags))
            db.executemany(ALIAS, ((form, sid) for form in sorted(aliases)))
            db.executemany(DERIVED_ALIAS, ((form, sid) for form in sorted(derived - aliases)))
            for kind in ("related", "antonym"):
                for ref in sense[kind]:
                    ordinal = ref[-1] if isinstance(ref[-1], int) else None
                    spelling = clean(ref[0])
                    kana = clean(ref[1]) if len(ref) > 1 and isinstance(ref[1], str) else None
                    links.append((sid, kind, spelling, kana, ordinal))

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
            db.execute(EDGE, (sid, targets[0][0], kind))
    return count
