"""Project JMdict senses through the pinned JMdictDB conjugation tables."""

from collections import defaultdict
from csv import DictReader
from dataclasses import dataclass
from functools import cache
from typing import NamedTuple

from ..sources import DATA, JAPANESE_MORPHOLOGY, verify

# JMdictDB conj.csv identifiers. The application indexes ordinary speech,
# keeping productive potentials distinct from direct inflections.
NONPAST, PAST, CONJUNCTIVE, PROVISIONAL, POTENTIAL = range(1, 6)
VOLITIONAL, CONTINUATIVE = 9, 13
PROGRESSIVE = "いる"
PROGRESSIVE_ENDINGS = ("て" + PROGRESSIVE, "で" + PROGRESSIVE)
# Compare variant readings in one script without changing the indexed surface.
HIRAGANA = {cp: cp - (ord("ァ") - ord("ぁ")) for cp in range(ord("ァ"), ord("ヶ") + 1)}


def takes_progressive(word: str, tag: str, auxiliary: bool) -> bool:
    if auxiliary:
        return False
    if tag != "v1":
        return tag.startswith("v") and tag != "v5r-i"
    # Restrict segmentation to ichidan verbs. A godan verb can have the
    # same kana reading with a different stem, e.g. 気に入る (きにいる).
    return not (word == PROGRESSIVE or word.endswith(PROGRESSIVE_ENDINGS))


def index_rule(tag: str, kind: int, negative: bool, formal: bool) -> bool:
    """Choose grammatical categories, leaving their actual spellings to JMdictDB."""
    if kind in {NONPAST, PAST}:
        return True
    if kind == POTENTIAL:
        # Only productive godan potentials are expanded as ichidan verbs.
        return tag.startswith("v5") and tag not in {"v5aru", "v5r-i"} and not (negative or formal)
    if kind == VOLITIONAL:
        return tag.startswith("v") and not negative
    return kind in {CONJUNCTIVE, PROVISIONAL, CONTINUATIVE} and not (negative or formal)


@dataclass(frozen=True, slots=True)
class Rule:
    kind: int
    negative: bool
    formal: bool
    trim: int
    ending: str
    kana: str
    kanji: str

    def apply(self, word: str) -> str:
        # Irregular sound changes replace the last kana of the stem. Written
        # kanji normally stay unchanged unless the table supplies a replacement.
        stem = word[: len(word) - self.trim]
        if stem and self.kana:
            change = self.kana if "ぁ" <= stem[-1] <= "ゖ" else self.kanji
            if change:
                stem = stem[:-1] + change
        return stem + self.ending


def read_tables(positions, conjugations) -> dict[str, list[Rule]]:
    tags = {r["id"]: r["kw"] for r in DictReader(positions, delimiter="\t")}
    result = defaultdict(list)
    for row in DictReader(conjugations, delimiter="\t"):
        tag = tags[row["pos"]]
        if not (tag.startswith("v") or tag in {"adj-i", "adj-ix"}):
            continue
        kind, negative, formal = int(row["conj"]), row["neg"] == "t", row["fml"] == "t"
        if not index_rule(tag, kind, negative, formal):
            continue
        result[tag].append(
            Rule(
                kind,
                negative,
                formal,
                int(row["stem"]),
                row["okuri"],
                row["euphr"],
                row["euphk"],
            )
        )
    for tag, rules in result.items():
        first = rules[0]
        if first.kind != NONPAST or first.negative or first.formal:
            raise ValueError(f"Missing citation form for {tag}")
        # Honorific -aru has an exceptional polite stem before -masu. The
        # desiderative follows the ordinary godan -ru continuative instead.
        if tag == "v5aru":
            regular = next(r for r in result["v5r"] if r.kind == CONTINUATIVE)
            result[tag] = [regular if r.kind == CONTINUATIVE else r for r in rules]
    return dict(result)


@cache
def paradigms() -> dict[str, list[Rule]]:
    for name, (_, digest) in JAPANESE_MORPHOLOGY.items():
        verify(DATA / name, digest)
    with (
        (DATA / "kwpos.csv").open(encoding="utf-8", newline="") as pos,
        (DATA / "conjo.csv").open(encoding="utf-8", newline="") as rules,
    ):
        return read_tables(pos, rules)


def inflections(form: str, rule: Rule, progressive: bool):
    yield form
    # The pinned table has inconsistent negative conditional rows. Derive
    # these uniformly from the actual past/negative.
    if rule.kind == PAST and not rule.formal:
        yield form + "ら"
    if rule.kind == NONPAST and rule.negative and not rule.formal and form.endswith("ない"):
        yield form[:-1] + "ければ"
    if rule.kind == CONJUNCTIVE and progressive:
        yield form + PROGRESSIVE
        yield form + "る"


def potential_forms(word: str):
    # Ability takes ichidan inflection, but is not a fresh lexical verb
    # licensed for further derivation (e.g. 読む -> 読める, not 読めたい).
    for rule in paradigms()["v1"]:
        if rule.kind in {NONPAST, PAST, CONJUNCTIVE, PROVISIONAL}:
            yield from inflections(rule.apply(word), rule, progressive=True)


class Forms(NamedTuple):
    direct: set[str]
    derived: set[str]
    stems: set[str]


def conjugate(word: str, tags, *, auxiliary: bool = False) -> Forms:
    direct, derived, stems = set(), set(), set()
    for tag in tags:
        if not (tag.startswith("v") or tag in {"adj-i", "adj-ix"}):
            continue
        rules = paradigms().get(tag)
        if not rules:
            continue
        # The affirmative plain non-past row defines the citation ending.
        base = rules[0]
        if tag == "vs":
            # Verbal nouns first acquire the auxiliary, then inflect as vs-i.
            verb = base.apply(word)
            direct.add(verb)
            inflected = conjugate(verb, ("vs-i",))
            direct.update(inflected.direct)
            stems.update(inflected.stems)
            continue
        if not word.endswith(base.ending):
            continue
        traditional = tag in {"vs-i", "vs-s"} and not word.endswith(base.kana + base.ending)
        progressive = takes_progressive(word, tag, auxiliary)
        for rule in rules[1:]:
            if rule.trim > len(word):
                continue
            # Suru written with a kanji stem does not freely substitute into
            # the kana paradigm. Index only the shared polite spellings.
            if traditional and not (rule.formal and rule.kind in {NONPAST, PAST}):
                continue
            form = rule.apply(word)
            if rule.kind == POTENTIAL:
                derived.update(potential_forms(form))
            elif rule.kind == CONTINUATIVE:
                # A reading can itself end in ます (覚ます). Only the table's
                # continuative supplies a stem, never a suffix stripped from an alias.
                if form:
                    stems.add(form)
                    direct.add(form + "たい")
            else:
                direct.update(inflections(form, rule, progressive))
    return Forms(direct, derived, stems)


def lookup_forms(forms: list[tuple[str, str]], tags, entry_tags: set[str]):
    """Only expand spellings and readings permitted for this particular sense."""
    aliases = {kana for spelling, kana in forms if kana != spelling}
    derived, stems = set(), set()
    # A regular suffix in an irregular adjective entry is bound to a
    # preceding word, not a freestanding spelling of that adjective.
    if "adj-ix" in entry_tags and "suf" in tags and "adj-i" in tags:
        return Forms(aliases, derived, stems)
    # A short -teru/-deru spelling is ambiguous. Treat it as a contraction
    # only if this sense also supplies the corresponding full reading.
    blocked_readings = set()
    if "v1" in tags:
        for spelling, kana in forms:
            reading = kana.translate(HIRAGANA)
            if reading.endswith(PROGRESSIVE_ENDINGS):
                blocked_readings.update((reading, reading.removesuffix(PROGRESSIVE) + "る"))
            if "exp" in tags and spelling.endswith("居る"):
                blocked_readings.add(reading)
        if "aux-v" in entry_tags:
            blocked_readings.add(PROGRESSIVE)
    for spelling, kana in forms:
        auxiliary = bool(blocked_readings) and kana.translate(HIRAGANA) in blocked_readings
        for surface in {spelling, kana}:
            inflected = conjugate(surface, tags, auxiliary=auxiliary)
            aliases.update(inflected.direct)
            derived.update(inflected.derived)
            stems.update(inflected.stems)
    return Forms(aliases, derived - aliases, stems - aliases - derived)
