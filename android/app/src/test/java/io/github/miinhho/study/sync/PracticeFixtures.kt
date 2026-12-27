package io.github.miinhho.study.sync

import io.github.miinhho.study.model.Practice

// Chunk IDs include the practice ID. Changing only the outer ID produces
// an invalid fixture whenever a generated dialogue has contextual chunks.
internal fun Practice.withTestId(newId: String): Practice = copy(
    id = newId,
    lines = lines.mapIndexed { index, line ->
        line.copy(chunks = line.chunks.map { chunk ->
            chunk.copy(sense = "chunk:$newId:$index:${chunk.start}:${chunk.end}")
        })
    },
)
