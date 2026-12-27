"""Read the ordinary inflection paradigms from SCOWL v2 source groups."""

import re
from collections.abc import Iterable
from itertools import groupby

# SCOWL groups a lemma and its continuation rows with a blank-line separator.
# Keep labels separate: two spellings can indicate different senses.
_ENTRY = re.compile(
    r"^(\d+)\b[^:]*: (?:([^:<>]+): )?([a-z]+|-) <(n|v|aj|av)>"
    r"(?: \{([^}]+)\})?(?: \([^)]+\))?(?:: (.*))?$"
)
_POS = {"n": "n", "v": "v", "aj": "a", "av": "r"}


def _spellings(fields: str):
    for slot in fields.split(", "):
        for variant in slot.strip("()").split(" | "):
            flags, _, form = variant.rpartition(": ")
            # * marks contextual plurals; † indicates a separate homonym.
            # Skip archaic/invalid spellings, possessives and empty slots.
            form = form.rstrip("*†")
            if not any(x in flags for x in "@x") and re.fullmatch("[a-z]+", form):
                yield form, flags == "~"


def read_scowl(lines: Iterable[str]) -> dict[tuple[str, str], dict[str, set[str]]]:
    """Index ordinary words up to size 70, excluding names and abbreviations."""
    index = {}
    secondary = {}
    for nonempty, block in groupby(lines, key=lambda line: bool(line.strip())):
        if not nonempty:
            continue
        # Continuation rows can precede their lemma. The same block can
        # contain both American and British spelling families.
        # Notes may contain commas, colons and proposed spellings. Strip them
        # after grouping so a comment-only row does not detach continuations.
        entries = (line.partition("#")[0].rstrip() for line in block)
        rows = [m.groups() for line in entries if (m := _ENTRY.match(line))]
        heads = {
            (region, pos, label): word for _, region, word, pos, label, _ in rows if word != "-"
        }
        for size, region, word, pos, label, fields in rows:
            if word == "-":
                word = heads.get((region, pos, label))
            if not word or int(size) > 70:
                continue
            variants = index.setdefault((word, _POS[pos]), {})
            forms = variants.setdefault(label or "", set())
            if fields:
                for form, legacy in _spellings(fields):
                    if legacy:
                        secondary.setdefault((word, _POS[pos], label or ""), set()).add(form)
                    else:
                        forms.add(form)
    # A legacy variant (~:) is weaker evidence than an explicit spelling
    # attached to another sense. Retain alternatives unique to this family.
    for (word, pos), variants in index.items():
        primary = set.union(*variants.values())
        for label, forms in variants.items():
            if alternates := secondary.get((word, pos, label)):
                forms.update(alternates - primary)
        # A labeled verb group may omit slots already given in the
        # ordinary paradigm. Never import a competing past into it.
        if pos == "v" and "" in variants:
            base = variants[""]
            for forms in variants.values():
                if forms and forms < base:
                    forms.update(base)
    return index
