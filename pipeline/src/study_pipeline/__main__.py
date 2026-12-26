"""Build and publish the complete PC study dictionary."""

import argparse

import faiss

from .build import rebuild
from .sources import DATA

if __name__ == "__main__":
    argparse.ArgumentParser(description=__doc__).parse_args()
    faiss.omp_set_num_threads(4)
    rebuild(DATA / "lexicon.sqlite")
