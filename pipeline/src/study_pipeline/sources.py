"""Public inputs. Do not publish these archives or the derived lexicon."""

from hashlib import file_digest
from pathlib import Path
from shutil import copyfileobj
from tempfile import TemporaryDirectory
from urllib.request import urlopen

DATA = Path(__file__).resolve().parents[2] / "data"
MODEL = "https://huggingface.co/intfloat/multilingual-e5-small/resolve/614241f622f53c4eeff9890bdc4f31cfecc418b3/onnx/"
DICTIONARIES = {
    "oewn.xml.gz": (
        "https://github.com/globalwordnet/english-wordnet/releases/download/2026-edition/english-wordnet-2026.xml.gz",
        "4be64823834af267cb311995bcd46fca7a64f1c7d5b5f21c3fd747f78b861c5c",
    ),
    "jmdict.zip": (
        "https://github.com/scriptin/jmdict-simplified/releases/download/3.6.2%2B20261221203755/jmdict-eng-3.6.2%2B20261221203755.json.zip",
        "7bfab59b86b0cc4a7ee3a81a137a10addd60119046ba916ec1eb34ce55f2c842",
    ),
}
EMBEDDER = {
    "model.onnx": (
        MODEL + "model.onnx",
        "ca456c06b3a9505ddfd9131408916dd79290368331e7d76bb621f1cba6bc8665",
    ),
    "tokenizer.json": (
        MODEL + "tokenizer.json",
        "0b44a9d7b51c3c62626640cda0e2c2f70fdacdc25bbbd68038369d14ebdf4c39",
    ),
}


def verify(path: Path, expected: str):
    with path.open("rb") as stream:
        if file_digest(stream, "sha256").hexdigest() != expected:
            raise ValueError(
                f"SHA256 mismatch for {path}. Check the source and remove the bad file."
            )


def prepare(files: dict[str, tuple[str, str]]):
    DATA.mkdir(exist_ok=True)
    for name, (url, digest) in files.items():
        destination = DATA / name
        if destination.exists():
            verify(destination, digest)
            continue
        print("Fetching", name, flush=True)
        with TemporaryDirectory(dir=DATA) as folder:
            temp = Path(folder) / name
            with urlopen(url, timeout=120) as response, temp.open("wb") as output:
                copyfileobj(response, output)
            verify(temp, digest)
            temp.replace(destination)
