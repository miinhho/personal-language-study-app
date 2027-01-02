from study_pipeline import sources
from study_pipeline.morphology.japanese import HIRAGANA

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
    "kJapaneseKun.txt": (
        "https://raw.githubusercontent.com/unicode-org/unicodetools/243a758f24ad7d9a900235c580d3ac97de8668e8/unicodetools/data/ucd/17.0.0/Unihan/kJapaneseKun.txt",
        "638365ae4c9ba2a83ef6c3cd4bd37b118884ae367d4feb9bd6bc587c986269d1",
    ),
    "kJapaneseOn.txt": (
        "https://raw.githubusercontent.com/unicode-org/unicodetools/243a758f24ad7d9a900235c580d3ac97de8668e8/unicodetools/data/ucd/17.0.0/Unihan/kJapaneseOn.txt",
        "a6e02f7982f01d4e2fd2082501bfd86e47887f65f60f91411685d7ccb826733f",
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


def unihan(text: str):
    for line in text.splitlines():
        points, values = line.split("\t")
        bounds = points.split("..")
        for point in range(int(bounds[0], 16), int(bounds[-1], 16) + 1):
            yield chr(point), values.split()


# Unihan records kJapanese in kana but kJapaneseKun and kJapaneseOn in romaji.
ROMAJI = dict(
    zip(
        "あいうえおかきくけこさしすせそたちつてとなにぬねのはひふへほまみむめもやゆよらりるれろわをん"
        "がぎぐげござじずぜぞだぢづでどばびぶべぼぱぴぷぺぽ",
        (
            "A I U E O KA KI KU KE KO SA SHI SU SE SO TA CHI TSU TE TO NA NI NU NE NO "
            "HA HI FU HE HO MA MI MU ME MO YA YU YO RA RI RU RE RO WA WO N "
            "GA GI GU GE GO ZA JI ZU ZE ZO DA JI ZU DE DO BA BI BU BE BO PA PI PU PE PO"
        ).split(),
        strict=True,
    )
)


def romaji(kana: str) -> str | None:
    text = kana.translate(HIRAGANA)
    result = ""
    for index, char in enumerate(text):
        if char == "っ":
            # A final sokuon has no following consonant to double.
            following = ROMAJI.get(text[index + 1 : index + 2], "")
            if not following.startswith(("K", "S", "T", "CH", "P")):
                return None
            result += "T" if following.startswith("CH") else following[0]
        elif char in "ゃゅょ" and result.endswith("I"):
            glide = "" if result.endswith(("SHI", "CHI", "JI")) else "Y"
            result = result[:-1] + glide + {"ゃ": "A", "ゅ": "U", "ょ": "O"}[char]
        elif char in "ぁぃぇぉ" and result.endswith("FU"):
            result = result[:-1] + {"ぁ": "A", "ぃ": "I", "ぇ": "E", "ぉ": "O"}[char]
        elif char == "ー" and result and result[-1] in "AIUEO":
            result += result[-1]
        elif char in ROMAJI:
            result += ROMAJI[char]
        else:
            return None
    return result


def rows(hanja: str, variants: str, japanese: str, kun_source: str, on_source: str):
    glosses = korean_glosses(hanja, variants)
    readings = dict(unihan(japanese))
    kun = dict(unihan(kun_source))
    on = dict(unihan(on_source))
    for glyph in sorted(glosses.keys() | readings.keys()):
        kun_readings, on_readings, other = [], [], []
        for kana in readings.get(glyph, []):
            key = romaji(kana)
            is_kun = key in kun.get(glyph, ())
            is_on = key in on.get(glyph, ())
            # Keep missing and conflicting classifications visible without a label.
            if is_kun == is_on:
                other.append(kana)
            elif is_kun:
                kun_readings.append(kana)
            else:
                on_readings.append(kana)
        groups = (kun_readings, on_readings, other)
        fields = [glyph, glosses.get(glyph, ""), *(" ".join(group) for group in groups)]
        yield "\t".join(fields).rstrip("\t") + "\n"


def build():
    sources.prepare(SOURCES)

    def read(name):
        return (sources.DATA / name).read_text(encoding="utf8")

    hanja = read("hanja.txt")
    table = "".join(
        rows(
            hanja,
            read("JPShinjitaiCharacters.txt"),
            read("kJapanese.txt"),
            read("kJapaneseKun.txt"),
            read("kJapaneseOn.txt"),
        )
    )
    copyright = "\n".join(
        line.removeprefix("# ") for line in hanja.split("\n\n", 1)[0].splitlines()
    )
    notices = (
        f"libhangul hanja.txt · single characters extracted\n{copyright}\n\n"
        "OpenCC JPShinjitaiCharacters.txt · mapped Japanese variants to Korean glosses\n"
        f"{read('OpenCC-LICENSE')}\n\n"
        "Unicode 17.0.0 Unihan · kJapanese (expanded ranges), classified with kJapaneseKun and kJapaneseOn\n"
        f"{read('Unicode-LICENSE')}"
    )
    assets = sources.DATA.parents[1] / "android/app/src/main/assets"
    assets.mkdir(parents=True, exist_ok=True)
    (assets / "kanji.tsv").write_text(table, encoding="utf8", newline="\n")
    (assets / "kanji-notices.txt").write_text(notices, encoding="utf8", newline="\n")


if __name__ == "__main__":
    build()
