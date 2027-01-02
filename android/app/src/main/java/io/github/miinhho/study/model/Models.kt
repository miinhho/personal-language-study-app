package io.github.miinhho.study.model

import kotlinx.serialization.EncodeDefault
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.Serializable

@Serializable
data class Practice(
    val id: String,
    val lang: String,
    val title: String,
    val category: String,
    val situation: String,
    val createdAt: Long,
    val lines: List<Line>,
    val tags: List<String> = emptyList(),
    @OptIn(ExperimentalSerializationApi::class)
    @EncodeDefault(EncodeDefault.Mode.NEVER)
    val study: Study? = null,
) {
    fun studyFor(source: Source): StudyItem? =
        if (source.practiceId == id) study?.item(source.line, source.usage) else null

    fun source(line: Int, usage: Usage) = Source(id, line, usage, study?.item(line, usage))
}

@Serializable
data class Line(
    val mine: Boolean,
    val text: String,
    val translation: String,
    val uses: List<Usage>,
    val reading: String = "",
    val chunks: List<Usage> = emptyList(),
    // Legacy practices have no alignment. In v2 even a kana-only line has an empty list.
    val ruby: List<Ruby>? = null,
)

internal val Line.expressions: List<Usage> get() = uses + chunks

@Serializable
data class Usage(
    val start: Int,
    val end: Int,
    val surface: String,
    val lemma: String,
    val sense: String,
    val meaning: String,
    @OptIn(ExperimentalSerializationApi::class)
    @EncodeDefault(EncodeDefault.Mode.NEVER)
    val baseMeaning: String? = null,
)

@Serializable
data class Progress(
    val practiceId: String,
    val firstAt: Long? = null,
    val lastAt: Long? = null,
    val line: Int = 0,
    val offset: Int = 0,
    val savedAt: Long? = null,
    val completedAt: Long? = null,
    // Per-device listening progress. The sync contract carries only the cursor.
    @kotlinx.serialization.Transient
    @androidx.room.ColumnInfo(defaultValue = "'[]'")
    val finishedLines: Set<Int> = emptySet(),
)

@Serializable
data class Source(
    val practiceId: String,
    val line: Int,
    val usage: Usage,
    // An offline projection, never part of a collection or lookup event.
    @kotlinx.serialization.Transient val study: StudyItem? = null,
) {
    val identity: Source get() = if (study == null) this else copy(study = null)
}

data class Word(
    val id: String,
    val lang: String,
    val lemma: String,
    val sense: String,
    val meaning: String,
    val collectedAt: Long,
    val day: String,
    val sources: List<Source>,
    val memory: Memory? = null,
) {
    // Later encounters add examples, not a new review prompt or a new memory.
    val original: Source? get() = sources.firstOrNull()
}

@Serializable
data class Folder(val id: String, val name: String, val wordIds: Set<String> = emptySet())

@Serializable
data class Kanji(val glyph: String, val meaning: String)

@Serializable
data class Event(
    val id: String,
    val lang: String,
    val kind: String,
    val at: Long,
    val day: String,
    val practiceId: String? = null,
    val wordId: String? = null,
    val folderId: String? = null,
    val source: Source? = null,
    val progress: Progress? = null,
    val folder: Folder? = null,
    val memory: Memory? = null,
    val rating: Int? = null,
    val direction: String? = null,
    val algorithm: String? = null,
    val parameters: String? = null,
    val generation: GenerationSettings? = null,
    val stream: String? = null,
    val sequence: Long? = null,
    @OptIn(ExperimentalSerializationApi::class)
    @EncodeDefault(EncodeDefault.Mode.NEVER)
    val kanji: Kanji? = null,
)

@Serializable
data class GenerationSettings(val daily: Int = 3, val unreadLimit: Int = 21) {
    init {
        require(daily in 0..10 && unreadLimit in 1..100)
    }
}

enum class ThemeMode { SYSTEM, LIGHT, DARK }

@Serializable
data class Settings(
    val translation: Boolean = true,
    val furigana: Boolean = true,
    val mask: Boolean = false,
    val speed: Float = 1f,
    val reduceMotion: Boolean = false,
    val grammarFavorites: Set<String> = emptySet(),
    val grammarLast: String? = null,
) {
    fun nextSpeed(): Float = when (speed) {
        1f -> 1.2f
        1.2f -> 0.8f
        else -> 1f
    }
}

internal val Word.isManual: Boolean get() = sense.startsWith("manual:")
