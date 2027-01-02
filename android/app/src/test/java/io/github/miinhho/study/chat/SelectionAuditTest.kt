package io.github.miinhho.study.chat

import io.github.miinhho.study.expression.rangeSource
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.validate
import java.io.File
import java.security.MessageDigest
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import org.junit.Assert.assertTrue
import org.junit.Test

class SelectionAuditTest {
    @Serializable
    private data class Pick(val sample: String, val line: Int, val surface: String)

    @Test
    fun frozenSelectionsOpenPreparedCards() {
        val folder = File(requireNotNull(System.getenv("STUDY_COLLECTION_AUDIT")))
        val digest = MessageDigest.getInstance("SHA-256")
        val practices = folder.resolve("raw.jsonl").readLines().map {
            Json.decodeFromString<Practice>(it).also { p -> p.validate() }
        }
        val bySample = practices.associateBy { digest.digest(it.id.toByteArray()).toHexString().take(10) }
        check(bySample.size == practices.size)
        val picks = folder.resolve("picks.jsonl").readLines().map { Json.decodeFromString<Pick>(it) }
        check(picks.isNotEmpty() && picks.distinct().size == picks.size)
        val selectedRoles = picks.groupBy { it.sample }.mapValues { (sample, targets) ->
            targets.map { bySample.getValue(sample).lines[it.line].mine }.toSet()
        }
        for (sample in bySample.keys) {
            check(selectedRoles[sample]?.size == 2) { "$sample needs selections from both speakers" }
        }
        val missing = picks.filter { pick ->
            val practice = bySample.getValue(pick.sample)
            val text = practice.lines[pick.line].text
            val start = text.indexOf(pick.surface)
            check(start >= 0 && start == text.lastIndexOf(pick.surface))
            val source = requireNotNull(practice.rangeSource(pick.line, start, start + pick.surface.length))
            source.usage.sense.startsWith("manual:")
        }
        assertTrue("Manual selections ${missing.size}/${picks.size}: $missing", missing.isEmpty())
    }
}
