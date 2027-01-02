"""Read all pages from the Go dictionary commands."""

import json
import subprocess


def _pages(binary, lexicon, lang, *query):
    args = [binary, "-lexicon", lexicon, "-lang", lang, *query]
    offset = 0
    while True:
        page = json.loads(subprocess.check_output([*args, "-offset", str(offset)], timeout=15))
        if not page:
            return
        yield from page
        if len(page) < 50:
            return
        offset += len(page)


def lookup(binary, lang, term, cue=None, *, lexicon):
    query = ["-lookup", term]
    if cue:
        query.extend(["-cue", cue])
    hits = {}
    for item in _pages(binary, lexicon, lang, *query):
        if item["id"] in hits:
            raise ValueError(f"Duplicate result for {term}: {item['id']}")
        hits[item["id"]] = item
    return hits


def related(binary, lang, source, *, lexicon):
    # A target may be both a native synonym and a nearest neighbor.
    seen = set()
    for item in _pages(binary, lexicon, lang, "-related", source):
        edge = item["id"], item["relation"]
        if edge in seen:
            raise ValueError(f"Duplicate relation for {source}: {edge}")
        seen.add(edge)
        yield item
