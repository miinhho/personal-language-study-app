package io.github.miinhho.study.practice

import io.github.miinhho.study.arrange.canArrange
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Usage
import java.text.Collator
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.util.Locale
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive

internal data class Suggestion(val example: Line) {
    val exampleKeyword get() = (example.uses.firstOrNull() ?: example.chunks.firstOrNull())?.lemma
}

internal data class PracticeMatch(val practice: Practice, val line: Line, val lineIndex: Int? = null)

internal enum class PracticeOrder(val title: String) {
    DEFAULT("추천순"),
    NEWEST("최신 생성순"),
    NAME("이름순"),
}

private val latest = compareByDescending<Practice> { it.createdAt }.thenBy { it.id }

internal fun readyPractices(practices: List<Practice>, lang: String) =
    practices.filter { it.lang == lang && it.lines.isNotEmpty() }

internal data class PracticeListItem(
    val id: String,
    val title: String,
    val lang: String,
    val excerpt: String,
    val unread: Boolean,
    val saved: Boolean,
    val completed: Boolean,
    val canArrange: Boolean = false,
)

internal fun Practice.listItem(
    progress: Progress?,
    excerpt: String = lines.first().text,
    checkArrangement: Boolean = false,
) =
    PracticeListItem(
        id, title, lang, excerpt,
        unread = progress?.firstAt == null && progress?.completedAt == null,
        saved = progress?.savedAt != null,
        completed = progress?.completedAt != null,
        canArrange = checkArrangement && canArrange(progress),
    )

internal class BrowsePage(
    val entries: List<Practice>,
    val spotlight: Suggestion?,
    val history: PracticeHistory?,
)

internal class PracticeCatalog(
    private val ready: List<Practice>,
    private val progress: Map<String, Progress>,
    val date: LocalDate,
    val zone: ZoneId,
    category: String? = null,
) {
    val waiting = ready.isEmpty()
    val all = if (category == null) ready else ready.filter { it.category == category }
    private val byCompletion = all.partition { progress[it.id]?.completedAt != null }
    private val completed = byCompletion.first
    private val completionOrder = compareByDescending<Practice> { progress[it.id]?.completedAt }.then(latest)
    val pending = byCompletion.second
    private val byStart by lazy { pending.partition { progress[it.id]?.firstAt != null } }
    private val ongoing by lazy {
        byStart.first.sortedWith(compareByDescending<Practice> {
            val record = progress.getValue(it.id)
            record.lastAt ?: record.firstAt
        }.then(latest))
    }
    private val unread get() = byStart.second
    val saved = all.filter { progress[it.id]?.savedAt != null }

    private val counts get() = PracticeCounts(waiting, pending.size, completed.size, saved.size)

    fun home() = PracticeUiState(
        highlights.map { PracticeCard(it.id, it.title, it.category, it.coverScene(), resume = progress[it.id]?.firstAt != null) },
        categoryRows,
        counts,
        completed.minWithOrNull(completionOrder)
            ?.let { it.listItem(progress[it.id], checkArrangement = true) }
            ?.takeIf { it.canArrange },
    )

    fun display(selection: BrowseSelection, events: List<Event>): BrowseUiState {
        val subset = if (selection.category == null) this
            else PracticeCatalog(ready, progress, date, zone, selection.category)
        val page = subset.browse(selection.tab, selection.order, events)
        val spotlight = page.spotlight?.let { SpotlightExample(it.example.text, it.exampleKeyword) }
        var previousDay: String? = null
        val entries = page.entries.mapIndexed { index, practice ->
            val day = page.history?.lastDay(practice)
            val section = when {
                index == 1 && spotlight != null -> "다른 실습"
                day == null || day == previousDay -> null
                day == date.toString() -> "오늘"
                day == date.minusDays(1).toString() -> "어제"
                else -> day
            }
            previousDay = day
            BrowseEntry(practice.listItem(progress[practice.id], checkArrangement = selection.tab == 1), section)
        }
        return BrowseUiState(selection, subset.counts, entries, spotlight)
    }

    private val categoryRows by lazy {
        val counts = linkedMapOf<String, Int>()
        for (practice in all) counts.putIfAbsent(practice.category, 0)
        for (practice in pending) counts[practice.category] = counts.getValue(practice.category) + 1
        counts.toList().chunked(2)
    }

    private val relatedIds by lazy {
        val topics = buildSet {
            for (practice in ready) {
                val record = progress[practice.id]
                if (record?.firstAt != null || record?.savedAt != null) {
                    add(practice.category)
                    addAll(practice.tags)
                }
            }
        }
        buildSet {
            for (practice in unread) {
                if (practice.category in topics || practice.tags.any { it in topics }) add(practice.id)
            }
        }
    }

    private fun Line.hasExpressions() = uses.isNotEmpty() || chunks.isNotEmpty()

    fun suggestion(practice: Practice): Suggestion {
        val example = practice.lines.firstOrNull { it.mine && it.hasExpressions() }
            ?: practice.lines.firstOrNull { it.hasExpressions() }
            ?: practice.lines.first()
        return Suggestion(example)
    }

    private val byDay by lazy {
        val start = date.atStartOfDay(zone).toInstant().toEpochMilli()
        val end = date.plusDays(1).atStartOfDay(zone).toInstant().toEpochMilli()
        unread.partition { it.createdAt in start until end }
    }

    val today by lazy { recommend(byDay.first) }
    private val earlier by lazy { recommend(byDay.second) }
    val highlights by lazy { withResume(today.ifEmpty { earlier }).take(4).toList() }

    private fun withResume(recommendations: List<Practice>) =
        ongoing.asSequence().take(1) + recommendations.asSequence() + ongoing.asSequence().drop(1)

    // Keep interest and recency order within each round of distinct categories.
    private fun recommend(pool: List<Practice>): List<Practice> {
        if (pool.isEmpty()) return emptyList()
        val ranked = pool.sortedWith(compareByDescending<Practice> { it.id in relatedIds }.then(latest))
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

    fun browse(tab: Int, order: PracticeOrder, events: List<Event>): BrowsePage {
        val entries = list(tab, order)
        val spotlight = if (tab == 0 && order == PracticeOrder.DEFAULT) entries.firstOrNull()?.let(::suggestion) else null
        val history = if (tab == 1 && order == PracticeOrder.DEFAULT && entries.isNotEmpty()) {
            PracticeHistory(progress, events, zone)
        } else null
        return BrowsePage(entries, spotlight, history)
    }

    fun arrangeable(): List<Practice> = list(1).filter { it.canArrange(progress[it.id]) }

    fun list(filter: Int, order: PracticeOrder = PracticeOrder.DEFAULT): List<Practice> {
        val pool = when (filter) {
            1 -> completed
            2 -> saved
            else -> pending
        }
        val comparator = when (order) {
            PracticeOrder.DEFAULT -> when (filter) {
                1 -> return pool.sortedWith(completionOrder)
                2 -> compareByDescending<Practice> { progress[it.id]?.savedAt }
                else -> return withResume(today + earlier).toList()
            }
            PracticeOrder.NAME -> compareBy<Practice, String>(Collator.getInstance(Locale.KOREAN)) { it.title }
            PracticeOrder.NEWEST -> latest
        }
        return pool.sortedWith(comparator.then(latest))
    }
}

internal class PracticeHistory(
    private val progress: Map<String, Progress>,
    events: List<Event>,
    private val zone: ZoneId,
) {
    private val days = buildMap {
        for (event in events) {
            val id = event.practiceId ?: continue
            if (event.kind == "completion" && event.at == progress[id]?.completedAt) put(id, event.day)
        }
    }

    fun lastDay(practice: Practice): String {
        val record = progress.getValue(practice.id)
        return days[practice.id] ?: Instant.ofEpochMilli(requireNotNull(record.completedAt))
            .atZone(zone).toLocalDate().toString()
    }
}

// StudyRepository snapshots already put newest practices first, including late arrivals.
internal class PracticeSearchIndex(private val newest: List<Practice>) {
    val waiting get() = newest.isEmpty()

    private class Completed(val term: String, val matches: List<PracticeMatch>)
    @Volatile private var previous: Completed? = null

    val all = object : AbstractList<PracticeMatch>() {
        override val size get() = newest.size
        override fun get(index: Int): PracticeMatch {
            val practice = newest[index]
            return PracticeMatch(practice, practice.lines.first())
        }
    }

    suspend fun search(query: String): List<PracticeMatch> {
        val key = query.trim()
        if (key.isEmpty()) return all
        // Extending a substring cannot introduce new dialogues. Check all lines of
        // each remaining dialogue, since the matching line may change as we type.
        val prior = previous
        if (prior != null && key.equals(prior.term, ignoreCase = true)) return prior.matches
        val candidates = if (prior != null && key.contains(prior.term, ignoreCase = true)) {
            prior.matches.asSequence().map { it.practice }
        } else newest.asSequence()
        val context = currentCoroutineContext()
        fun String.matchesQuery() = contains(key, ignoreCase = true)
        fun Usage.matchesQuery() = lemma.matchesQuery() || meaning.matchesQuery()
        val results = candidates.mapNotNull { p ->
            context.ensureActive()
            val match = p.lines.indexOfFirst { line ->
                line.text.matchesQuery() || line.translation.matchesQuery() || line.reading.matchesQuery() ||
                    line.uses.any { it.matchesQuery() } || line.chunks.any { it.matchesQuery() }
            }
            when {
                match >= 0 -> PracticeMatch(p, p.lines[match], match)
                p.title.matchesQuery() || p.situation.matchesQuery() || p.category.matchesQuery() ||
                    p.tags.any { it.matchesQuery() } -> PracticeMatch(p, p.lines.first())
                else -> null
            }
        }.toList()
        previous = Completed(key, results)
        return results
    }
}
