package io.github.miinhho.study.model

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
)

@Serializable
data class Line(
    val mine: Boolean,
    val text: String,
    val translation: String,
    val uses: List<Usage>,
    val reading: String = "",
    val chunks: List<Usage> = emptyList(),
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
)

@Serializable
data class Progress(
    val practiceId: String,
    val firstAt: Long? = null,
    val lastAt: Long? = null,
    val line: Int = 0,
    val offset: Int = 0,
    val savedAt: Long? = null,
)

@Serializable
data class Source(val practiceId: String, val line: Int, val usage: Usage)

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
)

@Serializable
data class GenerationSettings(val daily: Int = 3, val unreadLimit: Int = 21) {
    init {
        require(daily in 0..10 && unreadLimit in 1..100)
    }
}

enum class ThemeMode { SYSTEM, LIGHT, DARK }

data class StudyState(
    val lang: String = "en",
    val practices: List<Practice> = emptyList(),
    val progress: Map<String, Progress> = emptyMap(),
    val words: List<Word> = emptyList(),
    val folders: List<Folder> = emptyList(),
    val events: List<Event> = emptyList(),
    val settings: Settings = Settings(),
    val now: Long = System.currentTimeMillis(),
    val generationSettings: Map<String, GenerationSettings> = emptyMap(),
    val unreadCounts: Map<String, Int> = emptyMap(),
    val theme: ThemeMode = ThemeMode.SYSTEM,
) {
    fun generation(lang: String): GenerationSettings = generationSettings[lang] ?: GenerationSettings()
    fun unreadCount(lang: String): Int = unreadCounts[lang] ?: 0
}

@Serializable
data class Settings(
    val translation: Boolean = true,
    val furigana: Boolean = true,
    val mask: Boolean = false,
    val speed: Float = 1f,
    val reduceMotion: Boolean = false,
) {
    fun nextSpeed(): Float = when (speed) {
        1f -> 1.2f
        1.2f -> 0.8f
        else -> 1f
    }
}

internal val Word.isManual: Boolean get() = sense.startsWith("manual:")
