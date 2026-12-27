import json
import subprocess
import sys

import numpy as np
import pytest

from evaluation.scene_similarity import MAX_CHARS, MAX_SCENES, parse_request, similarities
from study_pipeline.encoder import BATCH


class FakeEncoder:
    def __init__(self):
        self.calls = []

    def embed(self, texts):
        self.calls.append(texts)
        return np.array([[1, 0] if text == "a" else [0, 1] for text in texts], dtype=np.float32)


def test_matrix_columns_are_history_then_queries_and_duplicates_are_encoded_once():
    model = FakeEncoder()
    assert similarities(["a", "b", "a"], ["b", "a"], model) == [
        [0, 1, 1, 0, 1],
        [1, 0, 0, 1, 0],
        [0, 1, 1, 0, 1],
    ]
    assert model.calls == [["b", "a"]]


@pytest.mark.parametrize(
    "value",
    [
        None,
        {},
        {"queries": [], "history": [], "extra": 1},
        {"queries": "a", "history": []},
        {"queries": [None], "history": []},
        {"queries": ["  "], "history": []},
        {"queries": ["x" * (MAX_CHARS + 1)], "history": []},
        {"queries": ["a"] * (MAX_SCENES + 1), "history": []},
    ],
)
def test_rejects_invalid_requests(value):
    with pytest.raises(ValueError):
        parse_request(value)


def test_cli_outputs_only_json_and_reports_invalid_input():
    command = [sys.executable, "-m", "evaluation.scene_similarity"]
    result = subprocess.run(
        command, input=b'{"queries":[],"history":[]}', capture_output=True, check=True
    )
    assert json.loads(result.stdout) == []
    assert not result.stderr
    result = subprocess.run(command, input=b"{", capture_output=True)
    assert result.returncode != 0
    assert not result.stdout
    assert b"scene similarity:" in result.stderr


def test_encodes_large_inputs_in_batches():
    model = FakeEncoder()
    scenes = [str(i) for i in range(2 * BATCH + 1)]
    result = similarities(scenes[:2], scenes[2:], model)
    assert all(0 < len(call) <= BATCH for call in model.calls)
    assert [text for call in model.calls for text in call] == scenes[2:] + scenes[:2]
    assert len(result) == 2
    assert all(len(row) == len(scenes) for row in result)
