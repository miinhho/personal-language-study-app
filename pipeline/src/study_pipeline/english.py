"""Import OEWN senses and relations, with sense-specific lookup forms."""

import sqlite3
from collections import defaultdict
from itertools import permutations, product
from xml.etree.ElementTree import iterparse

from .lexicon import ALIAS, EDGE, clean, key

# Common invariant, collective and mass nouns without a number marker in OEWN.
NO_REGULAR_PLURAL = frozenset(
    "advice aircraft baggage cattle deer equipment furniture homework information "
    "luggage moose money offspring people police reindeer rice salmon sheep software "
    "traffic trout".split()
)

# Final ch pronounced /k/ takes -s. OEWN does not supply pronunciations
# or explicit plural forms for these entries.
HARD_CH = frozenset(
    "amphibrach biotech cromlech dibrach diptych distich eparch epoch ethnarch exarch "
    "hierarch loch matriarch monarch oligarch patriarch stomach symposiarch tech triptych".split()
)


def regular_s(word):
    """Spelling shared by regular plurals and third-person singular verbs."""
    if len(word) > 1 and word.endswith("y") and word[-2] not in "aeiou":
        return word[:-1] + "ies"
    if word == "quiz":
        return "quizzes"
    if word not in HARD_CH and word.endswith(("ch", "sh", "s", "x", "z")):
        return word + "es"
    return word + "s"


def noun_forms(lemma, supplied, plurals):
    if not lemma.islower():
        return set()
    # OEWN records only some variants, and lists participles for the noun cry.
    if lemma == "cry":
        return {"cries"}
    forms = supplied - {lemma}
    if lemma in {"bus", "gas"}:
        return forms | {lemma + "es"}
    if lemma == "brother":
        return forms | {"brothers"}
    if supplied:
        return forms
    if not lemma.isascii() or not lemma.isalpha() or len(lemma) < 2:
        return set()
    if lemma in plurals or lemma in NO_REGULAR_PLURAL:
        return set()
    if lemma == "person":
        return {"people", "persons"}
    if lemma.endswith("woman"):
        return {lemma[:-3] + "men"}
    if lemma.endswith("child"):
        return {lemma + "ren"}
    if lemma.endswith(("foot", "tooth", "man")) and not lemma.endswith("human"):
        return set()
    if lemma.endswith("s") and not lemma.endswith(("ss", "us")):
        return set()
    return {regular_s(lemma)}


def noun_aliases(nouns, irregular):
    # Some plurals (men, teeth, data) are also entries in their own right.
    plurals = {form for forms in irregular.values() for form in forms}
    for lemma, senses in nouns.items():
        forms = noun_forms(lemma, irregular.get(lemma, set()), plurals)
        yield from product(sorted(forms), senses)


UNCHANGED_PAST = frozenset(
    "beset broadcast burst cast cost crosscut cut hit hurt inset let offset put read reset set "
    "shut slit split spread sublet typeset underbid undercut upset".split()
)
# The pinned OEWN attaches principal parts to the entry. These senses instead
# have a regular past. Key by source ID so unrelated phrasal verbs stay intact.
SENSE_PAST = {
    "oewn-lie__2.32.00..": ({"lay", "lain"}, "lied"),
    "oewn-hang__2.41.00..": ({"hung"}, "hanged"),
    "oewn-ring__2.35.00..": ({"rang", "rung"}, "ringed"),
    "oewn-ring__2.35.03..": ({"rang", "rung"}, "ringed"),
    "oewn-shine__2.35.00..": ({"shone"}, "shined"),
    "oewn-fly__2.35.01..": ({"flew", "flown"}, "flied"),
}


def verb_forms(lemma, irregular):
    # OEWN records irregulars on the head verb, e.g. took → take → take off.
    head, space, tail = lemma.partition(" ")
    if not head.isascii() or not head.isalpha():
        return
    if tail:
        # A dictionary-supplied multi-word form already contains its particle.
        yield from sorted(irregular.get(lemma, ()))
    forms = set(irregular.get(head, ()))
    # The pinned OEWN lists "singing" for both sing and singe.
    if head == "singe":
        forms.discard("singing")
        forms.add("singeing")
    if head == "taxi":
        forms.add("taxiing")
    if head in {"travel", "cancel"}:
        forms.add(head + "ing")
    if head == "be":
        forms.add("being")
    else:
        consonant_y = len(head) > 1 and head.endswith("y") and head[-2] not in "aeiou"
        if head != "have":
            forms.add(head + "es" if head in {"do", "go"} else regular_s(head))
        if not any(f.endswith("ing") for f in forms):
            drop_e = head.endswith("e") and not head.endswith(("ee", "oe", "ye"))
            forms.add((head[:-1] if drop_e else head) + "ing")
        # OEWN can supply only a participle (die → dying) or only an alternate
        # past (show → shown). Some verbs have no distinct past form at all.
        has_past = any(not form.endswith("ing") for form in irregular.get(head, ()))
        if head in {"sled", "bulldog"}:
            forms.add(head + head[-1] + "ed")
        elif (not has_past and head not in UNCHANGED_PAST) or head in {
            "burn",
            "cancel",
            "dream",
            "learn",
            "light",
            "saw",
            "show",
            "spell",
            "travel",
        }:
            forms.add(head[:-1] + "ied" if consonant_y else head.removesuffix("e") + "ed")
    for form in sorted(forms):
        yield form + space + tail


def verb_aliases(verbs, irregular):
    for lemma, senses in verbs.items():
        forms = set(verb_forms(lemma, irregular))
        for source, sid in senses:
            applicable = forms
            if source in SENSE_PAST:
                remove, past = SENSE_PAST[source]
                applicable = (forms - remove) | {past}
            for form in sorted(applicable):
                yield form, sid


def english(db: sqlite3.Connection, stream):
    count = 0
    members = defaultdict(list)
    definitions = {}
    contexts = {}
    links = []
    antonyms = []
    verbs = defaultdict(list)
    irregular = defaultdict(set)
    nouns = defaultdict(list)
    noun_irregular = defaultdict(set)
    for _, element in iterparse(stream):
        if element.tag == "LexicalEntry":
            attrs = element.find("Lemma").attrib
            lemma = clean(attrs["writtenForm"])
            is_verb = attrs.get("partOfSpeech") == "v"
            is_noun = attrs.get("partOfSpeech") == "n"
            if is_verb or is_noun:
                forms = irregular if is_verb else noun_irregular
                for form in element.findall("Form"):
                    forms[lemma].add(clean(form.attrib["writtenForm"]))
            for sense in element.findall("Sense"):
                count += 1
                sid = key("en", sense.attrib["id"])
                members[sense.attrib["synset"]].append((sid, lemma))
                # OEWN antonyms link lexical senses, not entire synsets.
                # Keep the exact endpoints so other synonyms do not inherit
                # an antonym they were never given by the source.
                for link in sense.findall("SenseRelation"):
                    if link.attrib["relType"] == "antonym":
                        antonyms.append((sid, key("en", link.attrib["target"])))
                if is_verb:
                    verbs[lemma].append((sense.attrib["id"], sid))
                elif is_noun:
                    nouns[lemma].append(sid)
        elif element.tag == "Synset":
            group = element.attrib["id"]
            definitions[group] = clean(element.findtext("Definition"))
            # Examples belong to the synset and can use a synonym of the target.
            contexts[group] = (
                element.attrib.get("lexfile", "").split(".")[0],
                clean(element.findtext("Example", "")),
            )
            for link in element.findall("SynsetRelation"):
                kind = link.attrib["relType"]
                if kind in {"hypernym", "similar", "also"}:
                    links.append((group, link.attrib["target"], kind))
        else:
            continue
        element.clear()

    db.executemany(
        "INSERT INTO senses VALUES(?,'en',?,?,'')",
        (
            (sid, lemma, definitions[group])
            for group, items in members.items()
            for sid, lemma in items
        ),
    )
    db.executemany(
        "INSERT INTO usage_hints VALUES(?,?,'',?)",
        ((sid, *contexts[group]) for group, items in members.items() for sid, _ in items),
    )
    db.executemany(ALIAS, verb_aliases(verbs, irregular))
    db.executemany(ALIAS, noun_aliases(nouns, noun_irregular))
    db.executemany(
        EDGE,
        (
            (a, b, "synonym")
            for items in members.values()
            for (a, _), (b, _) in permutations(items, 2)
        ),
    )
    db.executemany(
        EDGE,
        (
            (a, b, kind)
            for group, target, kind in links
            for (a, _), (b, _) in product(members[group], members[target])
            if a != b
        ),
    )
    known = {sid for items in members.values() for sid, _ in items}
    db.executemany(
        EDGE,
        (
            (source, target, "antonym")
            for source, target in antonyms
            if target in known and source != target
        ),
    )
    return count
