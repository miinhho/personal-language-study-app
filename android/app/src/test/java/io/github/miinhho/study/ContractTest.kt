package io.github.miinhho.study

import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.validate
import io.github.miinhho.study.sync.withTestId
import java.io.File
import kotlinx.serialization.json.Json
import org.junit.Assert.*
import org.junit.Test

class ContractTest {
    private inline fun <reified T> fixture(name: String): T =
        Json.decodeFromString(File("../../contracts/$name.json").readText())

    @Test
    fun practiceIdsExcludeReservedFirestoreNames() {
        val practice = fixture<Practice>("practice")
        for (id in listOf("____", "__demo__")) {
            assertThrows(IllegalArgumentException::class.java) { practice.withTestId(id).validate() }
        }
        for (id in listOf("___", "__demo", "demo__", "__a__b")) practice.withTestId(id).validate()
    }

    @Test
    fun selectionsUseOriginalUtf16Offsets() {
        for (name in listOf("practice", "practice-ja")) {
            val p = fixture<Practice>(name)
            p.validate()
            val line = p.lines.first()
            val u = line.uses.single()
            val splitPair = u.copy(start = 0, end = 1, surface = line.text.take(1))
            val shifted = u.copy(start = u.start - 1, end = u.end - 1)
            for (bad in listOf(listOf(u, u), listOf(shifted), listOf(splitPair))) {
                assertThrows(IllegalArgumentException::class.java) {
                    p.copy(lines = listOf(line.copy(uses = bad), p.lines.last())).validate()
                }
            }
            assertThrows(IllegalArgumentException::class.java) {
                p.copy(tags = p.tags + p.tags).validate()
            }
        }
    }

    @Test
    fun activityLinksToImmutablePractice() {
        val e = fixture<Event>("event")
        assertEquals(fixture<Practice>("practice").id, e.progress?.practiceId)
        assertEquals(e.at, e.progress?.firstAt)
        val collected = fixture<Event>("collect-ja")
        val practice = fixture<Practice>("practice-ja")
        val source = requireNotNull(collected.source)
        assertEquals(practice.id, source.practiceId)
        assertEquals(practice.lines[source.line].uses.single(), source.usage)
        assertEquals(collected.wordId, collected.memory?.wordId)
        assertEquals(Memory(requireNotNull(collected.wordId)), collected.memory)
    }
}
