package io.github.miinhho.study.model

import android.app.Application
import androidx.lifecycle.SavedStateHandle
import androidx.room.Room
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.review.ReviewUiState
import io.github.miinhho.study.review.ReviewViewModel
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ReviewQueueTest {
    @Test
    fun sharedWordRemainsInBothFoldersUntilLearningFinishes() =
        checkSharedWord("practice-study-ja.json", listOf(Ruby(0, 2, "おくる")))

    @Test
    fun lineRubyAloneDoesNotSupplyTheDictionaryReading() =
        checkSharedWord("practice-ja-v2.json", emptyList())

    @Test
    fun sharedLegacyWordKeepsItsScheduleWithoutInferredRuby() =
        checkSharedWord("practice-ja.json", emptyList())

    private fun checkSharedWord(fixture: String, expectedRuby: List<Ruby>) = runBlocking {
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        val foreground = Job()
        try {
            val repository = StudyRepository(db)
            val practice = Json.decodeFromString<Practice>(File("../../contracts/$fixture").readText())
            repository.receive(practice)
            val id = repository.collect(Source(practice.id, 0, practice.lines.first().uses.first()))
            repository.createFolder("ja", "Travel", id)
            repository.createFolder("ja", "Work", id)
            val queries = repository.screenQueries(CoroutineScope(foreground + Dispatchers.Default))
            requireNotNull(queries.foreground).start("ja")
            val folders = queries.folders("ja").first()
            assertEquals(2, folders.size)
            val word = requireNotNull(queries.wordById("ja", id).first())
            fun review(folder: String?, now: Long? = null) = ReviewViewModel(
                "ja", queries, kotlinx.coroutines.flow.flow { emit(now ?: System.currentTimeMillis()) }, flowOf(Settings()), folder, SavedStateHandle(),
            )
            suspend fun ReviewViewModel.current() = withTimeout(10_000) { state.first() }
            val session = review(null)
            val card = ReviewUiState.Card(word, 0, 1, expectedRuby)
            assertEquals(card, session.current())
            assertEquals(ReviewUiState.Complete(0, false), review("missing", word.collectedAt).current())
            for (folder in folders) assertEquals(card, review(folder.id, word.collectedAt).current())

            assertEquals(word.collectedAt, queries.wordSummaries("ja").first().single().reviewAt)
            repository.grade(id, 1)
            val again = requireNotNull(queries.wordById("ja", id).first())
            val due = requireNotNull(again.memory).due
            assertEquals(card.copy(word = again), session.current())
            for (folder in folders) {
                assertEquals(card.copy(word = again), review(folder.id, due - 1).current())
                assertEquals(card.copy(word = again), review(folder.id, due).current())
            }
            repository.grade(id, 3, again.memory)
            val learning = (session.current() as ReviewUiState.Card).word
            assertEquals(ReviewPhase.LEARNING_2, learning.memory?.phase)
            repository.grade(id, 3, learning.memory)
            assertEquals(ReviewUiState.Complete(1, false), session.current())
            for (folder in folders) assertEquals(ReviewUiState.Complete(0, false), review(folder.id).current())
        } finally {
            foreground.cancelAndJoin()
            db.close()
        }
    }
}
