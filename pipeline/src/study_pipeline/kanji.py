from study_pipeline import sources

SOURCES = {
    "hanja.txt": (
        "https://raw.githubusercontent.com/libhangul/libhangul/7aa71a1477093f8e26598e702bb74a08d880bf51/data/hanja/hanja.txt",
        "b1004034589f1357daaea3534a6136f6b5ef825afa8779886b20f0b7908bbe3b",
    ),
    "JPShinjitaiCharacters.txt": (
        "https://raw.githubusercontent.com/BYVoid/OpenCC/85cd9bb77114a9457f16e9cfddc2cb2cce7d96d9/data/dictionary/JPShinjitaiCharacters.txt",
        "12cec7250b873ef52b36d8f92218d4f92c0aaf5d8cd7c58fe42d9785bdcdc43a",
    ),
    "OpenCC-LICENSE": (
        "https://raw.githubusercontent.com/BYVoid/OpenCC/85cd9bb77114a9457f16e9cfddc2cb2cce7d96d9/LICENSE",
        "b534e465949558eec2597b04f5092b5e161236a68dfbfd04d547592ac3964308",
    ),
    "kJapanese.txt": (
        "https://raw.githubusercontent.com/unicode-org/unicodetools/243a758f24ad7d9a900235c580d3ac97de8668e8/unicodetools/data/ucd/17.0.0/Unihan/kJapanese.txt",
        "18238d3e59ea3aadeb478f45cdb3ee1dd2b4b61e776a7c2e976dcdab5e897362",
    ),
    "Unicode-LICENSE": (
        "https://raw.githubusercontent.com/unicode-org/unicodetools/243a758f24ad7d9a900235c580d3ac97de8668e8/LICENSE",
        "fe5c62b543e287981db198f2acfa0ca732d12591a1024536dc8fd85dacd77104",
    ),
}


def korean_glosses(hanja: str, variants: str) -> dict[str, str]:
    originals = {}
    for line in hanja.splitlines():
        fields = line.split(":", 2)
        if len(fields) == 3 and len(fields[1]) == 1 and fields[2].strip():
            originals.setdefault(fields[1], []).append(fields[2])

    # A shinjitai can merge several traditional forms and have its own Korean gloss.
    combined = originals.copy()
    for line in variants.splitlines():
        if not line or line.startswith("#"):
            continue
        glyph, forms = line.split("\t")
        mapped = [
            gloss if form == glyph else f"{form} {gloss}"
            for form in forms.split()
            for gloss in originals.get(form, [])
        ]
        if mapped:
            combined[glyph] = mapped + originals.get(glyph, [])
    return {glyph: " · ".join(dict.fromkeys(values)) for glyph, values in combined.items()}


def japanese_readings(japanese: str) -> dict[str, tuple[str, str]]:
    readings = {}
    for line in japanese.splitlines():
        points, kana = line.split("\t")
        kun, on = [], []
        for reading in kana.split():
            if "ぁ" <= reading[0] <= "ゖ":
                kun.append(reading)
            elif "ァ" <= reading[0] <= "ヺ":
                on.append(reading)
            else:
                raise ValueError(f"Unclassified kJapanese reading: {line}")
        bounds = points.split("..")
        for point in range(int(bounds[0], 16), int(bounds[-1], 16) + 1):
            readings[chr(point)] = (" ".join(kun), " ".join(on))
    return readings


def rows(hanja: str, variants: str, japanese: str):
    glosses = korean_glosses(hanja, variants)
    readings = japanese_readings(japanese)
    for glyph in sorted(glosses.keys() | readings.keys()):
        kun, on = readings.get(glyph, ("", ""))
        yield "\t".join((glyph, glosses.get(glyph, ""), kun, on)).rstrip("\t") + "\n"


def build():
    sources.prepare(SOURCES)

    def read(name):
        return (sources.DATA / name).read_text(encoding="utf8")

    hanja = read("hanja.txt")
    table = "".join(rows(hanja, read("JPShinjitaiCharacters.txt"), read("kJapanese.txt")))
    copyright = "\n".join(
        line.removeprefix("# ") for line in hanja.split("\n\n", 1)[0].splitlines()
    )
    notices = (
        f"libhangul hanja.txt · single characters extracted\n{copyright}\n\n"
        "OpenCC JPShinjitaiCharacters.txt · mapped Japanese variants to Korean glosses\n"
        f"{read('OpenCC-LICENSE')}\n\n"
        "Unicode 17.0.0 Unihan · kJapanese (expanded ranges, separated kun and on readings)\n"
        f"{read('Unicode-LICENSE')}"
    )
    assets = sources.DATA.parents[1] / "android/app/src/main/assets"
    assets.mkdir(parents=True, exist_ok=True)
    (assets / "kanji.tsv").write_text(table, encoding="utf8", newline="\n")
    (assets / "kanji-notices.txt").write_text(notices, encoding="utf8", newline="\n")


if __name__ == "__main__":
    build()
