"""Import OEWN entries and relations without conflating senses or parts of speech."""

import sqlite3
from collections import defaultdict
from dataclasses import dataclass
from itertools import permutations, product
from xml.etree.ElementTree import iterparse

from .lexicon import ALIAS, add_relations, clean, key
from .morphology.english import EnglishMorphology


@dataclass(frozen=True, slots=True)
class Sense:
    id: int
    lemma: str
    pos: str
    group: str
    instruments: tuple[tuple[str, str], ...]


@dataclass(frozen=True, slots=True)
class Synset:
    definition: str
    lexfile: str
    examples: tuple[str, ...]
    relations: tuple[tuple[str, str], ...]

    def evidence(self, group, members):
        related = [
            target for kind, target in self.relations if kind in {"hypernym", "domain_topic"}
        ]
        terms = (sense.lemma for ref in (group, *related) for sense in members.get(ref, ()))
        return " ".join((self.definition, *self.examples, *terms))


def _instruments(links):
    derived = {target for kind, target in links if kind == "derivation"}
    return tuple(
        (kind, target)
        for kind, target in links
        if kind in {"uses", "instrument", "by_means_of"} and target in derived
    )


def _aliases(morphology, senses, groups, members):
    for group, items in members.items():
        evidence = groups[group].evidence(group, members)
        for sense in items:
            instruments = {
                kind
                for kind, target in sense.instruments
                if (noun := senses.get(target)) is not None
                and noun.pos == "n"
                and noun.lemma == sense.lemma
                and groups[noun.group].lexfile == "noun.artifact"
            }
            forms = morphology.forms(
                sense.lemma,
                sense.pos,
                evidence,
                examples=groups[group].examples,
                instruments=instruments,
            )
            for form in sorted(forms):
                yield form, sense.id


def _edges(antonyms, senses, groups, members):
    # Antonyms link individual senses, unlike synonyms and hypernyms.
    for source, target in antonyms:
        if target in senses and source != target:
            yield senses[source].id, senses[target].id, "antonym"
    for group, items in members.items():
        for a, b in permutations(items, 2):
            yield a.id, b.id, "synonym"
        for kind, ref in groups[group].relations:
            if kind in {"hypernym", "similar", "also"}:
                for a, b in product(items, members.get(ref, ())):
                    if a.id != b.id:
                        yield a.id, b.id, kind


def english(db: sqlite3.Connection, stream, scowl=()):
    # OEWN definitions come after the entries that reference them. Allocate local
    # IDs while parsing so aliases and links can use the same objects at insertion.
    first_id = db.execute("SELECT coalesce(max(id),0)+1 FROM senses").fetchone()[0]
    senses = {}
    groups = {}
    members = defaultdict(list)
    supplied = defaultdict(set)
    antonyms = []
    for _, element in iterparse(stream):
        if element.tag == "LexicalEntry":
            attrs = element.find("Lemma").attrib
            lemma = clean(attrs["writtenForm"])
            pos = attrs.get("partOfSpeech", "")
            for form in element.findall("Form"):
                supplied[lemma, pos].add(clean(form.attrib["writtenForm"]))
            for node in element.findall("Sense"):
                source = node.attrib["id"]
                group = node.attrib["synset"]
                links = [
                    (r.attrib["relType"], r.attrib["target"]) for r in node.findall("SenseRelation")
                ]
                instruments = _instruments(links) if pos == "v" else ()
                sense = Sense(first_id + len(senses), lemma, pos, group, instruments)
                if source in senses:
                    raise ValueError(f"Duplicate OEWN sense {source}")
                senses[source] = sense
                members[group].append(sense)
                antonyms.extend((source, target) for kind, target in links if kind == "antonym")
        elif element.tag == "Synset":
            groups[element.attrib["id"]] = Synset(
                clean(element.findtext("Definition")),
                element.attrib.get("lexfile", ""),
                tuple(clean(ex.text or "") for ex in element.findall("Example")),
                tuple(
                    (r.attrib["relType"], r.attrib["target"])
                    for r in element.findall("SynsetRelation")
                ),
            )
        else:
            continue
        element.clear()

    db.executemany(
        "INSERT INTO senses VALUES(?,?,'en',?,?,'')",
        (
            (s.id, key("en", source), s.lemma, groups[s.group].definition)
            for source, s in senses.items()
        ),
    )
    # Examples may contain a synonym of the target, not the target itself.
    db.executemany(
        "INSERT INTO usage_hints VALUES(?,?,'',?)",
        (
            (s.id, g.lexfile.partition(".")[0], g.examples[0] if g.examples else "")
            for group, g in groups.items()
            for s in members.get(group, ())
        ),
    )
    db.executemany(ALIAS, _aliases(EnglishMorphology(scowl, supplied), senses, groups, members))
    add_relations(db, _edges(antonyms, senses, groups, members))
    return len(senses)
