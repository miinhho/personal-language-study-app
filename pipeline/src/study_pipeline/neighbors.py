"""Build exact per-language cosine neighborhoods, one hit per distinct spelling."""

import faiss

DEFAULT_K = 20


def edges(rows, vectors, k):
    index = faiss.IndexFlatIP(vectors.shape[1])
    index.add(vectors)
    # Most queries have few repeated lemmas. Widen only the ambiguous rows
    # instead of paying the worst-case retrieval cost on every query.
    for start in range(0, len(rows), 256):
        pending = list(range(start, min(start + 256, len(rows))))
        limit = min(len(rows), 2 * k + 8)
        while pending:
            scores, indices = index.search(vectors[pending], limit)
            retry = []
            for i, hits, weights in zip(pending, indices, scores, strict=True):
                source, lemma, _ = rows[i]
                seen = {lemma}
                matches = []
                for j, score in zip(hits, weights, strict=True):
                    target, other, _ = rows[j]
                    if other in seen:
                        continue
                    seen.add(other)
                    matches.append((source, target, min(1.0, max(-1.0, float(score)))))
                    if len(matches) == k:
                        break
                if len(matches) == k or limit == len(rows):
                    yield from matches
                else:
                    retry.append(i)
            pending = retry
            limit = min(len(rows), 2 * limit)
