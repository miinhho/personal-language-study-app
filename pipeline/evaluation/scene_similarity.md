# Local scene similarity

From the repository root, run the installed Python environment with
`pipeline/.venv/Scripts/python.exe -m study_pipeline.scene_similarity`.
With uv installed, the equivalent from `pipeline` is
`uv run --offline --no-sync python -m study_pipeline.scene_similarity`.
The command reads one UTF-8 JSON object from standard input and writes one JSON
matrix to standard output. It requires the existing `data/model.onnx` and
`data/tokenizer.json` files and never downloads them.

```json
{"queries":["A traveler asks when the last train leaves."],"history":["A traveler asks where to buy a ticket."]}
```

Rows follow `queries`. Columns follow `history` and then `queries`, including
the query itself. Values are cosine similarities of normalized embeddings.
Invalid input or a missing model produces a nonzero exit status and a message
on standard error. The request accepts up to 1,024 scenes of 4,096 characters
each. An empty query list returns an empty matrix.

Run `pipeline/.venv/Scripts/python.exe pipeline/evaluation/scene_similarity.py`
to inspect example scores. The examples are illustrative and do not establish a
universal cutoff. Korean paraphrases scored 0.9205–0.9606, while different
purposes in the same setting scored 0.8889–0.9211. A Korean scene and equivalent
English or Japanese descriptions scored 0.8519 and 0.8944 respectively.
The examples also score 0.9837 for opposite answers about attending a
meeting and 0.9528 for cancelling versus changing a hotel reservation.
Use the scores as a similarity signal, with explicit intent and polarity
checks when available.
