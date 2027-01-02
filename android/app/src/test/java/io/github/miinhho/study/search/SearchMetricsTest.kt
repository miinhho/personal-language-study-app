package io.github.miinhho.study.search

import io.github.miinhho.study.analytics.SearchScope
import io.github.miinhho.study.analytics.UxContext
import io.github.miinhho.study.analytics.payload
import org.junit.Assert.*
import org.junit.Test

class SearchMetricsTest {
    @Test fun oneSearchHasAtMostOneOpeningAndNeverIncludesTheTerm() {
        val events = mutableListOf<Pair<String, String>>()
        val metrics = SearchMetrics(SearchScope.Practice, "ja") { lang, id ->
            UxContext(lang, id, 0) { context, action ->
                val (event, fields) = action.payload()
                assertFalse(fields.any { it.value == "private" })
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
