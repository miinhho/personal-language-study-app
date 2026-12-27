"""Public inputs. Do not publish these archives or the derived lexicon."""

from hashlib import file_digest
from http.client import IncompleteRead
from importlib.metadata import version
from importlib.resources import files
from pathlib import Path
from random import uniform
from shutil import copyfileobj
from socket import EAI_AGAIN, gaierror
from tempfile import TemporaryDirectory
from time import sleep
from urllib.error import HTTPError, URLError
from urllib.request import urlopen

DATA = Path(__file__).resolve().parents[2] / "data"
MODEL = "https://huggingface.co/intfloat/multilingual-e5-small/resolve/614241f622f53c4eeff9890bdc4f31cfecc418b3/onnx/"
JMDICTDB = (
    "https://gitlab.com/yamagoya/jmdictdb/-/raw/"
    "c9c82328d0ba5b15c496c4a32116da105be29e4c/jmdictdb/data/"
)
JAPANESE_MORPHOLOGY = {
    "kwpos.csv": (
        JMDICTDB + "kwpos.csv",
        "485b5ac5d8a23a8bcd18e69ca2fdf21d231fb740780a6c7d7ccf40d65ed831e4",
    ),
    "conjo.csv": (
        JMDICTDB + "conjo.csv",
        "b2919a24ecc7f3cdf9b9478eb13526b76cb086c53000316ecb1781ff947c14f3",
    ),
}
ENGLISH_MORPHOLOGY = {
    "scowl-pre.txt": (
        "https://raw.githubusercontent.com/en-wl/wordlist/rel-2026.02.25/data/scowl-pre.txt",
        "c4f5cfaabce46bc6fe151c2aa29b121425aa045a14166ed6daaffe2cc872f0f3",
    ),
}
DICTIONARIES = {
    **ENGLISH_MORPHOLOGY,
    **JAPANESE_MORPHOLOGY,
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


def _transient(error: Exception) -> bool:
    if isinstance(error, HTTPError):
        return error.code in {408, 429, 500, 502, 503, 504}
    if isinstance(error, URLError):
        error = error.reason
    if isinstance(error, gaierror):
        return error.errno == EAI_AGAIN
    return isinstance(error, (TimeoutError, ConnectionError, IncompleteRead))


def _download(url: str, temp: Path):
    attempts = 5
    for attempt in range(attempts):
        try:
            with urlopen(url, timeout=120) as response, temp.open("wb") as output:
                copyfileobj(response, output)
            return
        except (URLError, TimeoutError, ConnectionError, IncompleteRead, gaierror) as error:
            if isinstance(error, HTTPError):
                error.close()
            if not _transient(error) or attempt + 1 == attempts:
                raise
            delay = 2**attempt * uniform(1, 2)
            print(f"{temp.name}: {error}. Retrying in {delay:.1f}s", flush=True)
            sleep(delay)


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
            _download(url, temp)
            verify(temp, digest)
            temp.replace(destination)


def inflection_resources():
    """Record the actual lexicon, overrides and models packaged with LemmInflect."""
    release = version("lemminflect")
    for resource in files("lemminflect").joinpath("resources").iterdir():
        if resource.is_file() and resource.name.endswith((".csv", ".gz")):
            with resource.open("rb") as stream:
                yield (
                    f"lemminflect/{resource.name}",
                    f"https://pypi.org/project/lemminflect/{release}/",
                    file_digest(stream, "sha256").hexdigest(),
                )
