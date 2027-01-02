package io.github.miinhho.study.data

import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.ReviewScheduler
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Study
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

private fun Map<String, Study>.forPractice(id: String) = grammarSource(id)?.study ?: get(id)

private fun Source.withStudy(material: Map<String, Study>): Source {
    val item = material.forPractice(practiceId)?.item(line, usage) ?: return this
    return copy(study = item)
}

private fun CollectedWord.withStudy(material: Map<String, Study>): Word {
    val card = model()
    return card.copy(sources = card.sources.map { it.withStudy(material) })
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

    private val material = byLanguage("practice_study") { lang ->
        dao.studies(lang).distinctUntilChanged().map { rows ->
            rows.associate { it.practiceId to json.decodeFromString<Study>(it.payload) }
        }.flowOn(Dispatchers.Default)
    }

    private val dialogues = byLanguage("practices") { lang ->
        catalogs.getValue(lang).observe(dao.latestPracticeRow())
    }

    fun practices(lang: String) =
        combine(dialogues.getValue(lang), material.getValue(lang)) { rows, studies ->
            if (studies.isEmpty()) rows else rows.map { practice ->
                studies[practice.id]?.let { practice.copy(study = it) } ?: practice
            }
        }.flowOn(Dispatchers.Default)

    private val textbook = dao.grammarSources().map { lessons ->
        lessons.map { json.decodeFromString<Practice>(it).let { stored -> grammarSource(stored.id) ?: stored } }
    }.flowOn(Dispatchers.Default).let { foreground?.reuse(it, "ja", "practices") ?: it }

    fun sourcePractices(lang: String): Flow<List<Practice>> =
        if (lang != "ja") practices(lang) else combine(practices(lang), textbook) { dialogues, lessons ->
            dialogues + lessons
        }.flowOn(Dispatchers.Default)

    fun practice(lang: String, id: String): Flow<Practice?> =
        combine(dao.watchPractice(lang, id), dao.watchStudy(id)) { payload, study ->
            grammarSource(id)?.takeIf { it.lang == lang } ?: payload?.let {
                json.decodeFromString<Practice>(it).copy(study = study?.let { json.decodeFromString<Study>(it) })
            }
        }.distinctUntilChanged().flowOn(Dispatchers.Default)

    private val records = byLanguage("progress", "practices") { lang ->
        dao.progressFor(lang).map { rows -> rows.associateBy { it.practiceId } }
            .distinctUntilChanged().flowOn(Dispatchers.Default)
    }

    fun progress(lang: String) = records.getValue(lang)

    fun progressForPractice(lang: String, id: String): Flow<Progress?> =
        dao.watchProgress(lang, id).distinctUntilChanged().flowOn(Dispatchers.Default)

    fun words(lang: String, kanji: Boolean = false): Flow<List<Word>> =
        combine(dao.words(lang, kanji).distinctUntilChanged(), material.getValue(lang)) { rows, studies ->
            rows.map { it.withStudy(studies) }
        }.flowOn(Dispatchers.Default)

    fun kanji(): Flow<List<Word>> = words("ja", kanji = true)

    fun kanjiSchedule() = dao.wordSummaries("ja", kanji = true).summaries()

    private val origins = AppendOnlySnapshot(Event::at) { after, through ->
        dao.encounters(after, through).map { json.decodeFromString<Event>(it) }
    }

    fun encounters(): Flow<List<Event>> =
        combine(origins.observe(dao.latestEventRow()), material.getValue("ja")) { events, studies ->
            events.map { it.copy(source = it.source?.withStudy(studies)) }
        }.flowOn(Dispatchers.Default)

    fun folderName(lang: String, folderId: String) = dao.folderName(lang, folderId).distinctUntilChanged()

    private val labels = byLanguage("words", "sources") { lang -> dao.wordLabels(lang) }

    private fun Flow<List<LabelRow>>.withStudy(lang: String) =
        combine(this, material.getValue(lang)) { rows, studies ->
            rows.map { row ->
                val item = if (row.practiceId != null && row.line != null && row.original != null) {
                    studies.forPractice(row.practiceId)?.item(row.line, row.original)
                } else null
                with(row.word) {
                    WordLabel(id, lang, lemma, sense, meaning, day, collectedAt, row.original,
                        item?.baseMeaning?.takeIf { it.isNotBlank() } ?: row.baseMeaning, item)
                }
            }
        }.distinctUntilChanged().flowOn(Dispatchers.Default)

    fun wordLabels(lang: String, folderId: String? = null): Flow<List<WordLabel>> =
        (if (folderId == null) labels.getValue(lang) else dao.memberLabels(lang, folderId)).withStudy(lang)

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
            .distinctUntilChanged().combine(material.getValue(lang)) { row, studies ->
                row?.withStudy(studies)
            }.flowOn(Dispatchers.Default)
    }

    fun wordById(lang: String, id: String): Flow<Word?> =
        dao.watchWordById(lang, id).distinctUntilChanged().combine(material.getValue(lang)) { row, studies ->
            row?.withStudy(studies)
        }.flowOn(Dispatchers.Default)

    private val collections = byLanguage("folders", "memberships") { lang ->
        dao.folderSummaries(lang).distinctUntilChanged().flowOn(Dispatchers.Default)
    }

    fun folderSummaries(lang: String): Flow<List<FolderSummary>> = collections.getValue(lang)

    fun folders(lang: String): Flow<List<Folder>> =
        dao.folders(lang).distinctUntilChanged().map { rows -> rows.map { it.model() } }.flowOn(Dispatchers.Default)

    fun events(lang: String): Flow<List<Event>> =
        histories.getValue(lang).observe(dao.latestEventRow())

    // A source always refers to an existing, immutable dialogue.
    private val occurrences = byLanguage("words", "sources") { lang -> dao.searchOccurrences(lang) }

    fun searchEntries(lang: String) =
        combine(occurrences.getValue(lang).distinctUntilChanged(), material.getValue(lang)) { rows, studies ->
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
                    val study = studies.forPractice(source.practiceId)?.item(source.line, source.usage)
                    SearchExample(source.usage, lines[source.practiceId to source.line], study)
                }
                val label = with(word) {
                    WordLabel(
                        id, lang, lemma, sense, meaning, day, collectedAt,
                        examples.firstOrNull()?.usage,
                        examples.firstNotNullOfOrNull { it.study?.baseMeaning?.takeIf(String::isNotBlank) ?: it.usage.baseMeaning },
                        examples.firstOrNull()?.study,
                    )
                }
                SearchEntry(label, examples)
            }
        }.flowOn(Dispatchers.Default)

    // Keep collection order without observing memory changes on every grade.
    fun savedSources(lang: String) =
        occurrences.getValue(lang).map { rows -> rows.mapNotNull { it.source } }
            .distinctUntilChanged().flowOn(Dispatchers.Default)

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
