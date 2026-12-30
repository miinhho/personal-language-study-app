package io.github.miinhho.study.books

import io.github.miinhho.study.data.SearchEntry
import io.github.miinhho.study.data.SearchExample
import io.github.miinhho.study.data.SearchLine
import io.github.miinhho.study.data.WordSummary
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Test

class BookStateTest {
    @Test
    fun homeCountsLearningStepsButWaitsForScheduledReviewsAndFutureCollections() = runBlocking {
        val day = "2026-12-25"
        val now = 86_400_000L
        val later = now + 600_000L
        val cards = listOf(
            WordSummary("first", day, now + 60_000L, ReviewPhase.LEARNING_1, now),
            WordSummary("second", day, later, ReviewPhase.LEARNING_2, now),
            WordSummary("missed", day, later, ReviewPhase.RELEARNING, now),
            WordSummary("scheduled", day, later, ReviewPhase.REVIEW, 600_000L),
            WordSummary("future", day, later, ReviewPhase.NEW, null),
            WordSummary("clock-reversed", day, later + 1, ReviewPhase.RELEARNING, now + 1),
        )
        val state = booksState("en", flowOf(cards), flowOf(emptyList()), flowOf(now)).first()
        assertEquals(6, state.total)
        assertEquals(3, state.due)
    }

    @Test
    fun collectionRefreshReadsCurrentTimeBeforeNextTick() = runBlocking {
        val rows = MutableStateFlow(emptyList<WordSummary>())
        var now = 10L
        val clock = flow {
            emit(now)
            awaitCancellation()
        }
        val states = Channel<BooksUiState>(Channel.UNLIMITED)
        val collection = launch {
            booksState("en", rows, flowOf(emptyList()), clock).collect { states.send(it) }
        }
        withTimeout(5_000L) {
            assertEquals(0, states.receive().due)
            now = 20L
            rows.value = listOf(WordSummary("new", "2026-12-25", 20L), WordSummary("later", "2026-12-25", 21L))
            val home = states.receive()
            assertEquals(2, home.total)
            assertEquals(1, home.due)
            assertEquals(mapOf("2026-12-25" to 2), home.counts)
        }
        collection.cancelAndJoin()
    }

    @Test
    fun dialogueSearchSubscribesOnceAndReleasesWhenCleared() = runBlocking {
        val use = Usage(0, 4, "Ride", "ride", "ride", "타다")
        val word = Word(
            "w", "en", use.lemma, use.sense, use.meaning, 1L, "2026-12-25", listOf(Source("trip", 0, use)),
        )
        var starts = 0
        val stopped = CompletableDeferred<Unit>()
        val example = SearchExample(use, SearchLine("Ride the bus.", "버스를 타세요."))
        val dialogues = flow {
            starts++
            try {
                emit(listOf(SearchEntry(word.label(), listOf(example))))
                awaitCancellation()
            } finally {
                stopped.complete(Unit)
            }
        }
        val labels = MutableStateFlow(listOf(word.label()))
        val model = BookSearchViewModel("en", labels, dialogues, flowOf(emptyList()))
        val query = MutableStateFlow("")
        val states = Channel<BookSearchUiState>(Channel.UNLIMITED)
        val collect = launch { model.results(query).collect { states.send(it) } }
        withTimeout(5_000L) {
            assertEquals(word.label(), states.receive().words.single())
            assertEquals(1, labels.subscriptionCount.value)
            assertEquals(0, starts)
            for (text in listOf("bus", "버스")) {
                query.value = text
                val matches = states.receive()
                assertEquals(text, matches.query)
                assertEquals(word.label(), matches.words.single())
                assertEquals(0, labels.subscriptionCount.value)
            }
            assertEquals(1, starts)
            query.value = "   "
            assertEquals("", states.receive().query)
            stopped.await()
            assertEquals(1, labels.subscriptionCount.value)
            collect.cancelAndJoin()
        }
    }
}
