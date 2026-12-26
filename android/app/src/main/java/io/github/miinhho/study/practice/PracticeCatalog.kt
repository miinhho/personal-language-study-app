package io.github.miinhho.study.practice

import io.github.miinhho.study.model.expressions

import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.StudyState
import java.text.Collator
import java.time.Instant
import java.time.ZoneId
import java.util.Locale

internal data class Suggestion(
    val score: Int,
    val reason: String,
    val example: Line,
    val keyword: String?,
    val learnerSpeech: Boolean = false,
    val hardLearner: Boolean = false,
) {
    val exampleKeyword get() = keyword ?: example.expressions.firstOrNull()?.lemma
}

internal data class PracticeMatch(val practice: Practice, val line: Line, val lineIndex: Int? = null)

internal enum class PracticeOrder(val title: String) {
    DEFAULT("추천순"),
    NEWEST("최신 생성순"),
    NAME("이름순"),
}

internal class PracticeCatalog(private val state: StudyState, category: String? = null) {
    private val ready = state.practices.filter { it.lang == state.lang && it.lines.isNotEmpty() }
    private val words by lazy { state.words.filter { it.lang == state.lang }.associateBy { it.lemma to it.sense } }
    private fun interestedTopics(): Set<String> = buildSet {
        for (practice in ready) {
            val progress = state.progress[practice.id]
            if (progress?.firstAt != null || progress?.savedAt != null) {
                add(practice.category)
                addAll(practice.tags)
            }
        }
    }

    val all = if (category == null) ready else ready.filter { it.category == category }
    val fresh = all.filter { state.progress[it.id]?.firstAt == null }
    val seen = all.filter { state.progress[it.id]?.firstAt != null }
    val saved = all.filter { state.progress[it.id]?.savedAt != null }
    val waiting = ready.isEmpty()
    val suggestions by lazy {
        val topics = interestedTopics()
        fresh.associate { it.id to suggest(it, topics) }
    }

    // Score the strongest single match per dialogue, so repeated tokens and long
    // dialogues have no advantage. The explanation points to that exact line.
    private fun suggest(practice: Practice, topics: Set<String>): Suggestion {
        val related = practice.category in topics || practice.tags.any { it in topics }
        var score = 0
        var example = practice.lines.firstOrNull { it.expressions.isNotEmpty() } ?: practice.lines.first()
        var keyword: String? = null
        var learnerSpeech = false
        var hardLearner = false
        for (line in practice.lines) {
            for (usage in line.expressions) {
                val word = words[usage.lemma to usage.sense] ?: continue
                val memory = word.memory
                val due = memory == null || memory.due <= state.now
                val difficult = memory?.rating == 1 || memory?.rating == 2
                val weight = (if (due) 4 else 0) + (if (difficult) 2 else 0)
                val hardLearnerMatch = difficult && line.mine
                if ((hardLearnerMatch && !hardLearner) || (hardLearnerMatch == hardLearner &&
                    (weight > score || (weight > 0 && weight == score && line.mine && !learnerSpeech)))) {
                    score = weight
                    keyword = usage.lemma
                    example = line
                    learnerSpeech = line.mine
                    hardLearner = hardLearnerMatch
                }
            }
        }
        val reason = when {
            score >= 4 -> "복습할 표현이 있는 대화"
            score > 0 -> "어려웠던 표현이 있는 대화"
            related -> "관심 있는 주제의 대화"
            else -> "새로 도착한 대화"
        }
        return Suggestion(score + if (related) 1 else 0, reason, example, keyword, learnerSpeech, hardLearner)
    }

    private val latest = compareByDescending<Practice> { it.createdAt }.thenBy { it.id }

    fun list(filter: Int, order: PracticeOrder = PracticeOrder.DEFAULT): List<Practice> {
        val pool = when (filter) {
            1 -> seen
            2 -> saved
            else -> fresh
        }
        val comparator = when (order) {
            PracticeOrder.DEFAULT -> when (filter) {
                1 -> compareByDescending<Practice> { state.progress[it.id]?.lastAt }
                2 -> compareByDescending<Practice> { state.progress[it.id]?.savedAt }
                else -> compareByDescending<Practice> { suggestions.getValue(it.id).hardLearner }
                    .thenByDescending { suggestions.getValue(it.id).score }
                    .thenByDescending { suggestions.getValue(it.id).learnerSpeech }
            }
            PracticeOrder.NAME -> compareBy<Practice, String>(Collator.getInstance(Locale.KOREAN)) { it.title }
            PracticeOrder.NEWEST -> latest
        }
        return pool.sortedWith(comparator.then(latest))
    }

    fun search(query: String): List<PracticeMatch> {
        val key = query.trim()
        fun String.matchesQuery() = contains(key, ignoreCase = true)
        return all.mapNotNull { p ->
            val match = if (key.isEmpty()) -1 else p.lines.indexOfFirst { line ->
                line.text.matchesQuery() || line.translation.matchesQuery() || line.reading.matchesQuery() ||
                    line.expressions.any { it.lemma.matchesQuery() || it.meaning.matchesQuery() }
            }
            when {
                match >= 0 -> PracticeMatch(p, p.lines[match], match)
                p.title.matchesQuery() || p.situation.matchesQuery() || p.category.matchesQuery() ||
                    p.tags.any { it.matchesQuery() } -> PracticeMatch(p, p.lines.first())
                else -> null
            }
        }.sortedWith(compareBy<PracticeMatch, Practice>(latest) { it.practice })
    }

    private val days by lazy {
        buildMap {
            for (event in state.events) {
                val id = event.practiceId ?: continue
                if (event.kind == "open" && event.at == state.progress[id]?.lastAt) put(id, event.day)
            }
        }
    }

    fun lastDay(practice: Practice): String {
        val progress = state.progress.getValue(practice.id)
        return days[practice.id] ?: Instant.ofEpochMilli(requireNotNull(progress.lastAt ?: progress.firstAt))
            .atZone(ZoneId.systemDefault()).toLocalDate().toString()
    }
}
