package io.github.miinhho.study.search

import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

class SearchTermsTest {
    @Test
    fun clearingCancelsPendingInputAndStartsAFreshSearch() = runBlocking {
        val edits = flowOf("ㅋ", "카", "카페", "  ", "カ", "カフ", " カフェ ")
        assertEquals(listOf("", "カフェ"), edits.searchTerms().toList())
    }
}
