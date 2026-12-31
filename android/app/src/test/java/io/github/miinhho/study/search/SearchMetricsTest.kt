package io.github.miinhho.study.search

import io.github.miinhho.study.analytics.UxContext
import org.junit.Assert.*
import org.junit.Test

class SearchMetricsTest {
    @Test fun oneSearchHasAtMostOneOpeningAndNeverIncludesTheTerm() {
        val events = mutableListOf<Pair<String, String>>()
        val metrics = SearchMetrics("practice", "ja") { lang, id ->
            UxContext(lang, id, 0) { context, event, fields ->
                assertFalse(fields.any { it.second == "private" })
                events.add(event to context.visitId)
            }
        }
        metrics.change("private")
        metrics.show("stale", 4)
        metrics.open("private", 2)
        metrics.change("private ")
        metrics.show("private", 2)
        metrics.open("private", 2)
        metrics.change("new")
        metrics.show("new", 0)
        metrics.change("")
        metrics.show("", 0)
        assertEquals(listOf("search_results_shown", "search_result_opened", "search_results_shown"), events.map { it.first })
        assertEquals(events[0].second, events[1].second)
        assertNotEquals(events[1].second, events[2].second)
    }
}
