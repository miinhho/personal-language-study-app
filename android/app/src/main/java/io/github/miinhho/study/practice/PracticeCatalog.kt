package io.github.miinhho.study.practice

import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.expressions
import java.text.Collator
import java.time.Instant
import java.time.ZoneId
import java.util.Locale

internal data class Suggestion(
    val related: Boolean,
    val example: Line,
) {
    val exampleKeyword get() = example.expressions.firstOrNull()?.lemma
}

internal data class PracticeMatch(val practice: Practice, val line: Line, val lineIndex: Int? = null)

internal enum class PracticeOrder(val title: String) {
    DEFAULT("추천순"),
    NEWEST("최신 생성순"),
    NAME("이름순"),
}

internal class PracticeCatalog(private val state: StudyState, category: String? = null) {
    private val ready = state.practices.filter { it.lang == state.lang && it.lines.isNotEmpty() }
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
        fresh.associate { practice ->
            val related = practice.category in topics || practice.tags.any { it in topics }
            val example = practice.lines.firstOrNull { it.mine && it.expressions.isNotEmpty() }
                ?: practice.lines.firstOrNull { it.expressions.isNotEmpty() }
                ?: practice.lines.first()
            practice.id to Suggestion(related, example)
        }
    }

    private val latest = compareByDescending<Practice> { it.createdAt }.thenBy { it.id }

    private val byDay by lazy {
        val zone = ZoneId.systemDefault()
        val today = Instant.ofEpochMilli(state.now).atZone(zone).toLocalDate()
        fresh.partition { Instant.ofEpochMilli(it.createdAt).atZone(zone).toLocalDate() == today }
    }

    val today by lazy { recommend(byDay.first) }
    private val earlier by lazy { recommend(byDay.second) }
    val highlights by lazy { today.ifEmpty { earlier }.take(4) }

    // Keep interest and recency order within each round of distinct categories.
    private fun recommend(pool: List<Practice>): List<Practice> {
        val ranked = pool.sortedWith(compareByDescending<Practice> { suggestions.getValue(it.id).related }.then(latest))
        val rounds = mutableListOf<MutableList<Practice>>()
        val counts = mutableMapOf<String, Int>()
        for (practice in ranked) {
            val round = counts.getOrDefault(practice.category, 0)
            if (round == rounds.size) rounds.add(mutableListOf())
            rounds[round].add(practice)
            counts[practice.category] = round + 1
        }
        return rounds.flatten()
    }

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
                else -> return today + earlier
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
