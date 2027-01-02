"""Build or refresh the complete PC study dictionary."""

import argparse
from pathlib import Path

import faiss

from .build import rebuild
from .sources import DATA

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--language", choices=("en", "ja"), help="refresh one language's source data"
    )
    parser.add_argument(
        "--reuse-only",
        action="store_true",
        help="stop if a download, inference or full neighbor search would be needed",
    )
    parser.add_argument(
        "--publish", type=Path, help="retry a verified replacement blocked by Windows"
    )
    parser.add_argument(
        "--stage", type=Path, help="write lexicon.next.sqlite for a later --publish"
    )
    args = parser.parse_args()
    if args.publish and (args.language or args.reuse_only or args.stage):
        parser.error("--publish must be used alone")
    faiss.omp_set_num_threads(4)
    rebuild(
        DATA / "lexicon.sqlite",
        language=args.language,
        reuse_only=args.reuse_only,
        publish=args.publish,
        stage=args.stage,
    )
