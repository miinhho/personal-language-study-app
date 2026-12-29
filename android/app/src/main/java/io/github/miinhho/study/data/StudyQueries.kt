package io.github.miinhho.study.data

import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.reviewAt
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map
import kotlinx.serialization.json.Json

internal data class WordSummary(val id: String, val day: String, val reviewAt: Long)

/** Cold reads. Each destination owns the lifetime and combination of its subscriptions. */
internal class StudyQueries(private val dao: StudyDao, private val json: Json) {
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

    fun practices(lang: String): Flow<List<Practice>> =
        catalogs.getValue(lang).observe(dao.latestPracticeRow())

    fun practice(lang: String, id: String): Flow<Practice?> =
        dao.watchPractice(lang, id).distinctUntilChanged()
            .map { payload -> payload?.let { json.decodeFromString<Practice>(it) } }
            .flowOn(Dispatchers.Default)

    fun progress(lang: String): Flow<Map<String, Progress>> =
        dao.progressFor(lang).map { rows -> rows.associateBy { it.practiceId } }
            .distinctUntilChanged().flowOn(Dispatchers.Default)

    fun progressForPractice(lang: String, id: String): Flow<Progress?> =
        dao.watchProgress(lang, id).distinctUntilChanged().flowOn(Dispatchers.Default)

    fun words(lang: String): Flow<List<Word>> =
        dao.words(lang).distinctUntilChanged().map { rows -> rows.map { it.model() } }.flowOn(Dispatchers.Default)

    fun folderName(lang: String, folderId: String) = dao.folderName(lang, folderId).distinctUntilChanged()

    fun wordLabels(lang: String, folderId: String? = null): Flow<List<WordLabel>> =
        (if (folderId == null) dao.wordLabels(lang) else dao.memberLabels(lang, folderId))
            .distinctUntilChanged().flowOn(Dispatchers.Default)

    fun wordSummaries(lang: String, folderId: String? = null): Flow<List<WordSummary>> =
        (if (folderId == null) dao.wordSummaries(lang) else dao.memberSchedules(lang, folderId))
            .distinctUntilChanged().map { rows ->
                rows.map { row -> WordSummary(row.id, row.day, reviewAt(row.collectedAt, row.due)) }
            }.flowOn(Dispatchers.Default)

    fun word(lang: String, lemma: String, sense: String): Flow<Word?> =
        dao.watchWord(lang, lemma, sense).distinctUntilChanged().map { it?.model() }.flowOn(Dispatchers.Default)

    fun wordById(lang: String, id: String): Flow<Word?> =
        dao.watchWordById(lang, id).distinctUntilChanged().map { it?.model() }.flowOn(Dispatchers.Default)

    fun folders(lang: String): Flow<List<Folder>> =
        dao.folders(lang).distinctUntilChanged().map { rows -> rows.map { it.model() } }.flowOn(Dispatchers.Default)

    fun events(lang: String): Flow<List<Event>> =
        histories.getValue(lang).observe(dao.latestEventRow())

    fun searchEntries(lang: String): Flow<List<SearchEntry>> =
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
                    WordLabel(id, lang, lemma, sense, meaning, day, collectedAt, examples.firstOrNull()?.usage)
                }
                SearchEntry(label, examples)
            }
        }.flowOn(Dispatchers.Default)

    fun generationSettings(): Flow<Map<String, GenerationSettings>> =
        dao.generationSettings().map { rows -> rows.associate { it.lang to it.model() } }
            .distinctUntilChanged().flowOn(Dispatchers.Default)

    fun unreadCounts(): Flow<Map<String, Int>> =
        dao.unreadCounts().map { rows -> rows.associate { it.lang to it.count } }
            .distinctUntilChanged().flowOn(Dispatchers.Default)
}
