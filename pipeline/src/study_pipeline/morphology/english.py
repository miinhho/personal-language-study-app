"""English lookup candidates from lexical evidence. Only dictionary-attested aliases are indexed."""

import re
from collections.abc import Iterable

from lemminflect import getAllInflections, getAllInflectionsOOV, getAllLemmas

from .scowl import read_scowl

_UPOS = {"n": "NOUN", "v": "VERB", "a": "ADJ", "r": "ADV"}


def _fallback(lemma, pos, supplied):
    """Use SPECIALIST dictionary entries and compatible OEWN forms only."""
    upos = _UPOS[pos]
    entries = getAllInflections(lemma, upos)
    forms = {form for values in entries.values() for form in values}
    for form in supplied - forms:
        analyses = getAllLemmas(form)
        if not analyses or lemma in analyses.get(upos, ()):
            forms.add(form)
    return forms


def _select(paradigms, supplied, evidence, head, instruments):
    """A shared spelling is not enough to assign all tenses to every sense."""
    if len(paradigms) == 1:
        return next(iter(paradigms.values()))
    common = set.intersection(*paradigms.values())
    context = evidence.casefold()
    matches = [
        forms
        for label, forms in paradigms.items()
        if any(
            re.search(r"\b" + re.escape(term) + r"\b", context)
            for term in (forms - common) | set(label.split(", "))
            if term and term != head
        )
    ]
    if not matches and instruments:
        # For verbs derived from an instrument noun, prefer a regular past
        # only when it singles out an attested SCOWL paradigm. The model
        # never supplies an alias itself.
        regular = set(getAllInflectionsOOV(head, "VERB")["VBD"])
        # A means may also be a process or pattern. Require independent
        # lexical support before treating that relation as a tool.
        if instruments == {"by_means_of"}:
            regular &= supplied
        matches = [forms for forms in paradigms.values() if (forms - common) & regular]
    if not matches and "" in paradigms:
        return paradigms[""]
    if not matches:
        # OEWN Forms describe the entry as a whole and must never
        # override a sense-specific match or an ordinary default.
        matches = [forms for forms in paradigms.values() if (forms - common) & supplied]
    return set.intersection(*matches) if matches else common


class EnglishMorphology:
    def __init__(self, scowl: Iterable[str], supplied: dict):
        self.paradigms = read_scowl(scowl)
        self.supplied = supplied

    def forms(self, lemma, pos, evidence="", *, examples=(), instruments=frozenset()):
        if pos not in _UPOS or not lemma.islower():
            return set()
        # Phrasal verbs inherit the paradigm of the head. Forms already
        # written as a phrase in OEWN remain intact.
        head, sep, tail = lemma.partition(" ") if pos == "v" else (lemma, "", "")
        explicit = self.supplied.get((lemma, pos), set())
        if not head.isalpha():
            return explicit - {lemma}
        supplied = self.supplied.get((head, pos), set())
        paradigms = self.paradigms.get((head, pos))
        if pos == "n":
            analyses = getAllLemmas(head, "NOUN")
            if analyses and head not in analyses["NOUN"]:
                return set()
        if paradigms:
            forms = _select(paradigms, supplied, evidence, head, instruments)
            if pos == "n" and len(paradigms) > 1 and examples:
                # A matching domain label can erase an explicitly exemplified plural.
                # Recover only whole words attested for this noun, never a full paradigm.
                words = set(re.findall(r"\b[a-z]+\b", " ".join(examples).casefold()))
                forms = forms | (words & set.union(*paradigms.values()))
        else:
            forms = _fallback(head, pos, supplied)
        aliases = {form + sep + tail for form in forms if form != head}
        if tail:
            aliases.update(explicit - {lemma})
        return aliases
