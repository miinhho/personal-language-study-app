"""Compare scene descriptions for offline evaluation with the local multilingual E5 encoder."""

import json
import sys
from itertools import batched

import numpy as np

from study_pipeline.encoder import BATCH, Encoder
from study_pipeline.sources import DATA

MAX_SCENES = 1024
MAX_CHARS = 4096


def parse_request(value):
    if not isinstance(value, dict) or set(value) != {"queries", "history"}:
        raise ValueError("Expected an object with queries and history")
    for key in ("queries", "history"):
        items = value[key]
        if not isinstance(items, list) or any(
            not isinstance(item, str) or not item.strip() or len(item) > MAX_CHARS for item in items
        ):
            raise ValueError(
                f"{key} must contain nonempty strings of at most {MAX_CHARS} characters"
            )
    if len(value["queries"]) + len(value["history"]) > MAX_SCENES:
        raise ValueError(f"At most {MAX_SCENES} scenes are supported")
    return value["queries"], value["history"]


def similarities(queries, history, model):
    if not queries:
        return []
    scenes = history + queries
    unique = list(dict.fromkeys(scenes))
    vectors = np.concatenate([model.embed(list(batch)) for batch in batched(unique, BATCH)])
    positions = {scene: i for i, scene in enumerate(unique)}
    query_vectors = vectors[[positions[scene] for scene in queries]]
    scene_vectors = vectors[[positions[scene] for scene in scenes]]
    return np.clip(query_vectors @ scene_vectors.T, -1.0, 1.0).tolist()


def main():
    try:
        queries, history = parse_request(json.load(sys.stdin.buffer))
        if queries and not all(
            (DATA / name).is_file() for name in ("model.onnx", "tokenizer.json")
        ):
            raise ValueError("Local model.onnx and tokenizer.json are required in pipeline/data")
        result = similarities(queries, history, Encoder())
        json.dump(result, sys.stdout, allow_nan=False, separators=(",", ":"))
        sys.stdout.write("\n")
    except (ValueError, OSError, RuntimeError) as exc:
        print(f"scene similarity: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
