package io.github.miinhho.study

import java.io.File
import kotlinx.serialization.json.Json
import org.junit.Assert.*
import org.junit.Test

class ContractTest {
    private inline fun <reified T> fixture(name: String): T =
        Json.decodeFromString(File("../../contracts/$name.json").readText())

    @Test
    fun selectionsUseOriginalUtf16Offsets() {
        for (name in listOf("practice", "practice-ja")) {
            val p = fixture<Practice>(name)
            p.validate()
            val line = p.lines.first()
            val u = line.uses.single()
            for (bad in listOf(listOf(u, u), listOf(u.copy(start = u.start - 1, end = u.end - 1)))) {
                assertThrows(IllegalArgumentException::class.java) {
                    p.copy(lines = listOf(line.copy(uses = bad), p.lines.last())).validate()
                }
            }
        }
    }

    @Test
    fun activityLinksToImmutablePractice() {
        val e = fixture<Event>("event")
        assertEquals(fixture<Practice>("practice").id, e.progress?.practiceId)
        assertEquals(e.at, e.progress?.firstAt)
    }
}
