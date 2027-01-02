package io.github.miinhho.study.review

import androidx.lifecycle.SavedStateHandle
import io.github.miinhho.study.data.WordSummary
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.ReviewScheduler
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.currentPhase
import io.github.miinhho.study.model.learnerExample
import io.github.miinhho.study.ui.lemmaRuby
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.first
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

internal fun intervals(word: Word, now: Long): List<String> {
    val memory = word.memory ?: Memory(word.id)
    return (1..4).map { rating ->
        val next = ReviewScheduler.grade(memory, rating, now)
        val interval = next.due - now
        when {
            // A learning step eligible for this session may be asked again immediately.
            ReviewScheduler.canStudy(next.currentPhase, next.due, now) -> "한 번 더"
            interval < 86_400_000L -> "${interval / 60_000}분"
            else -> "${interval / 86_400_000}일"
        }
    }
}

private data class Turn(val card: WordSummary?, val completed: Int, val total: Int)

private val WordSummary.key get() = "$id@$lastReview"

private fun WordSummary.priority(now: Long) = when {
    reviewAt > now -> 3
    phase.isShortTerm -> 0
    phase == ReviewPhase.REVIEW -> 1
    else -> 2
}

private suspend fun Word.promptRuby(practiceById: suspend (String) -> Practice?): List<Ruby> {
    val source = original ?: return emptyList()
    if (lang != "ja") return emptyList()
    source.study?.let { study ->
        return if (study.lemmaReading.isBlank() || study.lemmaReading == lemma) emptyList()
        else listOf(Ruby(0, lemma.length, study.lemmaReading))
    }
    val practice = practiceById(source.practiceId) ?: return emptyList()
    return practice.lines.getOrNull(source.line)?.lemmaRuby(source.usage).orEmpty()
}

internal class ReviewSession(
    private val saved: SavedStateHandle,
) {
    private val revealed = saved.getStateFlow<String?>("revealed", null)

    fun reveal(memory: Memory) {
        saved["revealed"] = "${memory.wordId}@${memory.lastReview}"
    }

    // Only a committed transition out of the queue counts. Losing folder membership
    // or scheduling another learning step must never look like a successful recall.
    private fun next(words: List<WordSummary>, now: Long): Turn {
        val previous = saved.get<String>("current")
        val active = words.find { it.id == previous }
        val sameTurn = active != null && active.key == saved.get<String>("turn")
        var completed = saved.get<Int>("completed") ?: 0
        if (!sameTurn && active?.phase == ReviewPhase.REVIEW && active.lastReview != null) completed++
        val queue = words.filter { it.canStudy(now) }
        val card = if (sameTurn && active in queue) active else queue.minWithOrNull(
            compareBy<WordSummary> { it.priority(now) }
                // Rotate early steps by last attempt so repeated failures cannot starve other cards.
                .thenBy { if (it.reviewAt > now) it.lastReview else it.reviewAt },
        )
        saved["current"] = card?.id
        saved["turn"] = card?.key
        saved["completed"] = completed
        return Turn(card, completed, completed + queue.size)
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    fun observe(
        summaries: Flow<List<WordSummary>>,
        wordById: (String) -> Flow<Word?>,
        practiceById: suspend (String) -> Practice?,
        examples: Flow<ReviewExamples>,
        clock: Flow<Long>,
        settings: Flow<Settings>,
    ): Flow<ReviewUiState> {
        val cards = summaries.map { words ->
            val now = clock.first()
            withContext(Dispatchers.Main.immediate) { next(words, now) }
        }.distinctUntilChanged()
        return cards.flatMapLatest { turn ->
            val id = turn.card?.id
            if (id == null) {
                settings.map { ReviewUiState.Complete(turn.completed, it.reduceMotion) }
            } else {
                val prompt = wordById(id).filterNotNull().filter {
                    it.memory?.lastReview == turn.card.lastReview
                }.map { word ->
                    ReviewUiState.Card(word, turn.completed, turn.total, word.promptRuby(practiceById))
                }
                combine(prompt, revealed) { front, shown ->
                    front to (shown == turn.card.key)
                }.flatMapLatest { (front, shown) ->
                    if (shown) {
                        examples.flatMapLatest { it.answer(front.word, clock) }.map { front.copy(answer = it) }
                    } else flowOf(front)
                }.combine(settings) { card, preferences ->
                    card.copy(speed = preferences.speed)
                }
            }
        }.distinctUntilChanged()
    }
}
