"""Check repository-local Markdown links against files in the Git index."""

import re
import subprocess
from functools import cache
from pathlib import Path
from urllib.parse import unquote, urlsplit


@cache
def prose(path):
    text = path.read_text(encoding="utf-8")
    return re.sub(r"^~~~.*?^~~~|^\x60{3}.*?^\x60{3}", "", text, flags=re.M | re.S)


def anchors(path):
    for title in re.findall(r"^#{1,6}\s+(.+)", prose(path), re.M):
        yield re.sub(r"[^\w -]", "", title.lower()).replace(" ", "-")


def issues(files):
    for path in files:
        if path.suffix != ".md":
            continue
        for href in re.findall(r"\]\(([^)\s]+)\)", prose(path)):
            link = urlsplit(href)
            if link.scheme or link.netloc:
                continue
            target = (path.parent / unquote(link.path)).resolve() if link.path else path
            if target not in files and not any(target in f.parents for f in files):
                yield f"{path.name}: untracked or missing target {href}"
            elif link.fragment and target.suffix == ".md":
                if unquote(link.fragment) not in anchors(target):
                    yield f"{path.name}: missing heading {href}"


if __name__ == "__main__":
    root = Path(__file__).resolve().parents[1]
    tracked = subprocess.check_output(["git", "ls-files", "-z"], cwd=root)
    files = {(root / name.decode()).resolve() for name in tracked.split(b"\0") if name}
    failures = sorted(issues(files))
    if failures:
        raise SystemExit("\n".join(failures))
