package io.github.miinhho.study.textbook

import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.validate
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

@Serializable
internal data class Textbook(val chapters: List<Chapter>) {
    val entries get() = chapters.flatMap { chapter ->
        chapter.lessons.mapIndexed { index, lesson -> Entry(chapter.title, index + 1, lesson) }
    }

    fun checked(): Textbook = apply {
        val ids = mutableSetOf<String>()
        require(chapters.isNotEmpty())
        chapters.forEach { chapter ->
            require(chapter.title.isNotBlank() && chapter.lessons.isNotEmpty())
            chapter.lessons.forEach { lesson ->
                require(ids.add(lesson.id) && lesson.id.matches(Regex("grammar_[a-z_]+_v[1-9][0-9]*")))
                lesson.practice.validate()
                require(lesson.practice.lang == "ja" && lesson.title == lesson.practice.title)
                require(lesson.form.isNotBlank() && lesson.description.isNotBlank() && lesson.goal.isNotBlank())
                require(lesson.emphasis.size == lesson.practice.lines.size)
                lesson.practice.lines.forEachIndexed { i, line ->
                    require(line.uses.isNotEmpty() && lesson.emphasis[i].isNotBlank() && lesson.emphasis[i] in line.text)
                }
            }
        }
    }
}

@Serializable
internal data class Chapter(val title: String, val lessons: List<Lesson>)

@Serializable
internal data class Lesson(
    val title: String,
    val goal: String,
    val form: String,
    val description: String,
    val emphasis: List<String>,
    val practice: Practice,
) {
    val id get() = practice.id
    fun highlight(line: Int): IntRange {
        val part = emphasis[line]
        val start = practice.lines[line].text.indexOf(part)
        return start until start + part.length
    }
}

internal data class Entry(val chapter: String, val number: Int, val lesson: Lesson) {
    val label get() = number.toString().padStart(2, '0')

    fun matches(query: String): Boolean = with(lesson) {
        val term = query.trim().trimStart('〜', '～', '~')
        listOf(chapter, title, goal, form, description).any { term in it } ||
            practice.lines.any { term in it.text || term in it.translation || term in it.reading }
    }
}

internal val lessons: List<Entry> by lazy {
    val text = checkNotNull(Textbook::class.java.getResourceAsStream("/textbook.json"))
        .bufferedReader().use { it.readText() }
    Json.decodeFromString<Textbook>(text).checked().entries
}

internal fun grammarPractice(id: String): Practice? =
    if (id.startsWith("grammar_")) lessons.find { it.lesson.id == id }?.lesson?.practice else null

internal fun grammarLessonId(practiceId: String): String? = grammarPractice(practiceId)?.id

internal fun Settings.toggleLesson(id: String): Settings = copy(
    grammarFavorites = if (id in grammarFavorites) grammarFavorites - id else grammarFavorites + id,
)
