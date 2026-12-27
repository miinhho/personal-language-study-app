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
                yield form


def read_scowl(lines: Iterable[str]) -> dict[tuple[str, str], dict[str, set[str]]]:
    """Index ordinary words up to size 70, excluding names and abbreviations."""
    index = {}
    for nonempty, block in groupby(lines, key=lambda line: bool(line.strip())):
        if not nonempty:
            continue
        # Continuation rows can precede their lemma. The same block can
        # contain both American and British spelling families.
        rows = [m.groups() for line in block if (m := _ENTRY.match(line))]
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
                forms.update(_spellings(fields))
    return index
