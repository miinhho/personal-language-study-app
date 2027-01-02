package io.github.miinhho.study.data

import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.ReviewScheduler
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.reviewAt
import io.github.miinhho.study.model.reviewPhase
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.map
import kotlinx.serialization.json.Json

internal data class WordSummary(
    val id: String,
    val day: String,
    val reviewAt: Long,
    val phase: ReviewPhase = ReviewPhase.NEW,
    val lastReview: Long? = null,
) {
    fun canStudy(now: Long): Boolean =
        (lastReview == null || lastReview <= now) && ReviewScheduler.canStudy(phase, reviewAt, now)
}

/** Reuse bounded, cross-screen reads. ID-specific details remain cold. */
internal class StudyQueries(
    private val dao: StudyDao,
    private val json: Json,
    val foreground: ForegroundReads? = null,
) {
    // Keep just the newest snapshot per supported language, never an active subscription.
    private val catalogs = listOf("en", "ja").associateWith { lang ->
        AppendOnlySnapshot(Practice::createdAt) { after, through ->
            dao.practices(lang, after, through).map { json.decodeFromString<Practice>(it) }
        }
    }
    private val histories = catalogs.keys.associateWith { lang ->
        AppendOnlySnapshot(Event::at) { after, through ->
            dao.history(lang, after, through).map { json.decodeFromString<Event>(it) }
        }
    }

    private fun <T : Any> byLanguage(vararg tables: String, read: (String) -> Flow<T>) =
        catalogs.keys.associateWith { lang ->
            val source = read(lang)
            foreground?.reuse(source, lang, *tables) ?: source
        }

    private val dialogues = byLanguage("practices") { lang ->
        catalogs.getValue(lang).observe(dao.latestPracticeRow())
    }

    fun practices(lang: String) = dialogues.getValue(lang)

    private val textbook = dao.grammarSources().map { lessons ->
        lessons.map { json.decodeFromString<Practice>(it) }
    }.flowOn(Dispatchers.Default).let { foreground?.reuse(it, "ja", "practices") ?: it }

    fun sourcePractices(lang: String): Flow<List<Practice>> =
        if (lang != "ja") practices(lang) else combine(practices(lang), textbook) { dialogues, lessons ->
            dialogues + lessons
        }.flowOn(Dispatchers.Default)

    fun practice(lang: String, id: String): Flow<Practice?> =
        dao.watchPractice(lang, id).distinctUntilChanged()
            .map { payload -> payload?.let { json.decodeFromString<Practice>(it) } ?: grammarSource(id)?.takeIf { it.lang == lang } }
            .flowOn(Dispatchers.Default)

    private val records = byLanguage("progress", "practices") { lang ->
        dao.progressFor(lang).map { rows -> rows.associateBy { it.practiceId } }
            .distinctUntilChanged().flowOn(Dispatchers.Default)
    }

    fun progress(lang: String) = records.getValue(lang)

    fun progressForPractice(lang: String, id: String): Flow<Progress?> =
        dao.watchProgress(lang, id).distinctUntilChanged().flowOn(Dispatchers.Default)

    fun words(lang: String): Flow<List<Word>> =
        dao.words(lang).distinctUntilChanged().map { rows -> rows.map { it.model() } }.flowOn(Dispatchers.Default)

    fun kanji(): Flow<List<Word>> = dao.words("ja", kanji = true)
        .distinctUntilChanged().map { rows -> rows.map { it.model() } }.flowOn(Dispatchers.Default)

    fun kanjiSchedule() = dao.wordSummaries("ja", kanji = true).summaries()

    private val origins = AppendOnlySnapshot(Event::at) { after, through ->
        dao.encounters(after, through).map { json.decodeFromString<Event>(it) }
    }

    fun encounters(): Flow<List<Event>> = origins.observe(dao.latestEventRow())

    fun folderName(lang: String, folderId: String) = dao.folderName(lang, folderId).distinctUntilChanged()

    private val labels = byLanguage("words", "sources") { dao.wordLabels(it) }

    fun wordLabels(lang: String, folderId: String? = null): Flow<List<WordLabel>> =
        (if (folderId == null) labels.getValue(lang) else dao.memberLabels(lang, folderId))
            .distinctUntilChanged().flowOn(Dispatchers.Default)

    private val summaries = byLanguage("words", "memories") { dao.wordSummaries(it).summaries() }

    // Start each session from Room even while a grade is invalidating the shared list.
    fun reviewSchedule(lang: String, folderId: String? = null) =
        (if (folderId == null) dao.wordSummaries(lang) else dao.memberSchedules(lang, folderId)).summaries()

    fun wordSummaries(lang: String, folderId: String? = null): Flow<List<WordSummary>> =
        if (folderId == null) summaries.getValue(lang) else reviewSchedule(lang, folderId)

    private fun Flow<List<WordSchedule>>.summaries() = distinctUntilChanged().map { rows ->
        rows.map { row ->
            WordSummary(
                row.id, row.day, reviewAt(row.collectedAt, row.due),
                reviewPhase(row.phase, row.lastReview, row.rating ?: 0), row.lastReview,
            )
        }
    }.flowOn(Dispatchers.Default)

    fun word(lang: String, source: Source): Flow<Word?> = with(source.usage) {
        dao.watchWord(lang, lemma, sense, source.contextPrefix, meaning)
            .distinctUntilChanged().map { it?.model() }.flowOn(Dispatchers.Default)
    }

    fun wordById(lang: String, id: String): Flow<Word?> =
        dao.watchWordById(lang, id).distinctUntilChanged().map { it?.model() }.flowOn(Dispatchers.Default)

    private val collections = byLanguage("folders", "memberships") { lang ->
        dao.folderSummaries(lang).distinctUntilChanged().flowOn(Dispatchers.Default)
    }

    fun folderSummaries(lang: String): Flow<List<FolderSummary>> = collections.getValue(lang)

    fun folders(lang: String): Flow<List<Folder>> =
        dao.folders(lang).distinctUntilChanged().map { rows -> rows.map { it.model() } }.flowOn(Dispatchers.Default)

    fun events(lang: String): Flow<List<Event>> =
        histories.getValue(lang).observe(dao.latestEventRow())

    // A source always refers to an existing, immutable dialogue.
    private val searchable = byLanguage("words", "sources") { lang ->
        dao.searchOccurrences(lang).distinctUntilChanged().map { rows ->
            val required = rows.mapNotNull { it.source }.groupBy({ it.practiceId }, { it.line })
            val lines = mutableMapOf<Pair<String, Int>, SearchLine>()
            // Practices are immutable. Read each referenced dialogue once in bounded
            // batches and keep only the text of the collected lines.
            for (ids in required.keys.chunked(400)) {
                for (payload in dao.sourceDialogues(lang, ids)) {
                    val practice = json.decodeFromString<Practice>(payload)
                    for (index in required.getValue(practice.id)) {
                        val line = practice.lines.getOrNull(index) ?: continue
                        lines[practice.id to index] = SearchLine(line.text, line.translation)
                    }
                }
            }
            rows.groupBy { it.word.id }.values.map { occurrences ->
                val word = occurrences.first().word
                val examples = occurrences.mapNotNull { row ->
                    val source = row.source ?: return@mapNotNull null
                    SearchExample(source.usage, lines[source.practiceId to source.line])
                }
                val label = with(word) {
                    WordLabel(
                        id, lang, lemma, sense, meaning, day, collectedAt,
                        examples.firstOrNull()?.usage, examples.firstNotNullOfOrNull { it.usage.baseMeaning },
                    )
                }
                SearchEntry(label, examples)
            }
        }.flowOn(Dispatchers.Default)
    }

    // Keep collection order without observing memory changes on every grade.
    private val sources = byLanguage("words", "sources") { lang ->
        dao.searchOccurrences(lang).map { rows -> rows.mapNotNull { it.source } }
            .distinctUntilChanged().flowOn(Dispatchers.Default)
    }

    fun savedSources(lang: String) = sources.getValue(lang)

    fun searchEntries(lang: String) = searchable.getValue(lang)

    private val plans =
        dao.generationSettings().map { rows -> rows.associate { it.lang to it.model() } }
            .distinctUntilChanged().flowOn(Dispatchers.Default)
            .let { foreground?.reuse(it, null, "generation_settings") ?: it }

    fun generationSettings(): Flow<Map<String, GenerationSettings>> = plans

    private val counts =
        dao.unreadCounts().map { rows -> rows.associate { it.lang to it.count } }
            .distinctUntilChanged().flowOn(Dispatchers.Default)
            .let { foreground?.reuse(it, null, "practices", "progress") ?: it }

    fun unreadCounts(): Flow<Map<String, Int>> = counts
}
