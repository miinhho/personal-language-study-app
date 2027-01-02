package io.github.miinhho.study.search

import io.github.miinhho.study.analytics.SearchScope
import io.github.miinhho.study.analytics.UxContext
import io.github.miinhho.study.analytics.payload
import org.junit.Assert.*
import org.junit.Test

class SearchMetricsTest {
    @Test fun localSearchDistinguishesGrammarAndKanjiWithoutSharingTheTerm() {
        for (scope in listOf(SearchScope.Grammar, SearchScope.Kanji)) {
            val sent = mutableListOf<Map<String, Any>>()
            val metrics = SearchMetrics(scope, "ja") { lang, id ->
                UxContext(lang, id, 0) { _, event -> sent.add(event.payload().fields) }
            }
            metrics.change("query")
            metrics.show("query", 0)
            metrics.change("other")
            metrics.open("other", 1)
            metrics.open("other", 1)
            assertEquals(listOf(
                mapOf("scope" to scope.wire, "state" to "zero"),
                mapOf("scope" to scope.wire, "state" to "results"),
                mapOf("scope" to scope.wire),
            ), sent)
        }
    }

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
