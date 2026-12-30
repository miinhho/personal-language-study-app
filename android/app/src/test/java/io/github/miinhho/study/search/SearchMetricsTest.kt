package io.github.miinhho.study.search

import org.junit.Assert.assertEquals
import org.junit.Test

class SearchMetricsTest {
    @Test
    fun openingAnotherMatchOnReturnDoesNotEndTheSameQueryTwice() {
        val events = mutableListOf<Pair<String, Map<String, Any?>>>()
        val exposure = SearchExposure("one") { name, props -> events.add(name to props.toMap()) }
        exposure.open("folder", 0)
        exposure.open("word", 4)
        exposure.end("back")

        assertEquals(
            listOf("search_result_opened", "search_ended", "search_result_opened"),
            events.map { it.first },
        )
        assertEquals(mapOf("query_id" to "one", "reason" to "open"), events[1].second)
        assertEquals(false, events.first().second["follow_up"])
        assertEquals(true, events.last().second["follow_up"])
        assertEquals("1", events.first().second["rank_bucket"])
        assertEquals("4+", events.last().second["rank_bucket"])
    }

    @Test
    fun clearingOrChangingTheTermEndsOnlyAnExposedQuery() {
        val ended = mutableListOf<Map<String, Any?>>()
        val exposure = SearchExposure("two") { _, props -> ended.add(props.toMap()) }
        exposure.end("edit")
        exposure.end("clear")
        assertEquals(listOf(mapOf("query_id" to "two", "reason" to "edit")), ended)
    }
}
