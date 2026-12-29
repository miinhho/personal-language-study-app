package io.github.miinhho.study.review

import androidx.lifecycle.SavedStateHandle
import io.github.miinhho.study.data.WordSummary
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Fsrs
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.hasRubyBase
import io.github.miinhho.study.model.learnerExample
import io.github.miinhho.study.model.rubyFor
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.withContext

internal sealed interface ReviewUiState {
    data class Complete(val completed: Int, val reduceMotion: Boolean) : ReviewUiState
    data class Card(
        val word: Word,
        val completed: Int,
        val total: Int,
        val ruby: List<Ruby>,
        val answer: ReviewAnswer? = null,
        val speed: Float = 1f,
    ) : ReviewUiState
}

internal data class ReviewAnswer(val line: Line?, val learnerExample: Source?, val intervals: List<String>)

internal class ReviewExamples(
    private val practices: List<Practice>,
    private val progress: Map<String, Progress>,
) {
    fun answer(word: Word, clock: Flow<Long>): Flow<ReviewAnswer> {
        val source = word.original
        val line = source?.let { origin ->
            practices.find { it.id == origin.practiceId }?.lines?.getOrNull(origin.line)
        }
        val example = learnerExample(word.lang, practices, progress, word, listOfNotNull(source))
        return clock.map { now -> ReviewAnswer(line, example, intervals(word, now)) }
    }
}

private fun intervals(word: Word, now: Long): List<String> {
    val memory = word.memory ?: Memory(word.id)
    return (1..4).map { rating ->
        val interval = Fsrs.grade(memory, rating, now).due - now
        if (interval < 86_400_000L) "${interval / 60_000}분" else "${interval / 86_400_000}일"
    }
}

private data class Turn(val wordId: String?, val completed: Int, val total: Int)

private suspend fun Word.promptRuby(practiceById: suspend (String) -> Practice?): List<Ruby> {
    val source = original ?: return emptyList()
    if (lang != "ja" || !source.usage.surface.hasRubyBase()) return emptyList()
    val practice = practiceById(source.practiceId) ?: return emptyList()
    return practice.lines.getOrNull(source.line)?.rubyFor(source.usage).orEmpty()
}

internal class ReviewSession(
    private val folderId: String?,
    private val saved: SavedStateHandle,
) {
    private val cutoff = saved.get<Long>("cutoff") ?: System.currentTimeMillis().also { saved["cutoff"] = it }
    private val revealed = saved.getStateFlow<String?>("revealed", null)

    fun reveal(id: String) {
        saved["revealed"] = id
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    fun observe(
        summaries: Flow<List<WordSummary>>,
        wordById: (String) -> Flow<Word?>,
        practiceById: suspend (String) -> Practice?,
        folders: Flow<List<Folder>>,
        examples: Flow<ReviewExamples>,
        clock: Flow<Long>,
        settings: Flow<Settings>,
    ): Flow<ReviewUiState> {
        val cards = combine(summaries, folders) { collection, groups ->
            val due = collection.filter { it.reviewAt <= cutoff }
            // Changing membership while viewing the source is not a grade.
            val initiallyDue = withContext(Dispatchers.Main.immediate) {
                saved.get<Int>("initialCount") ?: due.size.also { saved["initialCount"] = it }
            }
            val completed = (initiallyDue - due.size).coerceAtLeast(0)
            val queue = if (folderId == null) due else {
                val members = groups.find { it.id == folderId }?.wordIds.orEmpty()
                due.filter { it.id in members }
            }
            val next = queue.minByOrNull { it.reviewAt }
            Turn(next?.id, completed, completed + queue.size)
        }.distinctUntilChanged()
        return cards.flatMapLatest { turn ->
            val id = turn.wordId
            if (id == null) {
                settings.map { ReviewUiState.Complete(turn.completed, it.reduceMotion) }
            } else {
                val prompt = wordById(id).filterNotNull().map { word ->
                    ReviewUiState.Card(word, turn.completed, turn.total, word.promptRuby(practiceById))
                }
                combine(prompt, revealed) { front, shown ->
                    front to (shown == front.word.id)
                }.flatMapLatest { (front, shown) ->
                    if (!shown) flowOf(front)
                    else examples.flatMapLatest { it.answer(front.word, clock) }.map { front.copy(answer = it) }
                }.combine(settings) { card, preferences ->
                    card.copy(speed = preferences.speed)
                }
            }
        }.distinctUntilChanged()
    }
}
