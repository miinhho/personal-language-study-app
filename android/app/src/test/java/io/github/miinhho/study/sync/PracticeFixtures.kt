package io.github.miinhho.study.sync

import io.github.miinhho.study.model.Practice
import java.io.File

// Explicit paths let CI use public fixtures without replacing local study data.
internal fun pcPracticeFiles(): List<File> {
    val en = System.getenv("STUDY_TEST_PRACTICE_EN")?.takeIf { it.isNotBlank() }
    val ja = System.getenv("STUDY_TEST_PRACTICE_JA")?.takeIf { it.isNotBlank() }
    require((en == null) == (ja == null)) { "Specify both test practice paths" }
    return listOf(
        File(en ?: "../../data/generated-practice.json"),
        File(ja ?: "../../data/generated-ja.json"),
    )
}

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
