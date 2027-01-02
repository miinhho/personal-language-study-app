package io.github.miinhho.study.navigation

import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.StudyWrites
import kotlinx.serialization.Serializable

@Serializable internal data object Home : NavKey
@Serializable internal data class Browse(val category: String?, val filter: Int) : NavKey
@Serializable internal data class Chat(val id: String, val line: Int?, val visit: Int = 0) : NavKey
@Serializable internal data class Folder(val id: String?) : NavKey
@Serializable internal data object Calendar : NavKey
@Serializable internal data class Review(val folderId: String?) : NavKey
@Serializable internal data class Search(val books: Boolean) : NavKey
@Serializable internal data class Preferences(val sync: Boolean = false) : NavKey

@Serializable internal data class WordDetail(val id: String, val reviewing: Boolean) : NavKey
@Serializable internal data class Glyph(val glyph: String, val reviewing: Boolean = false) : NavKey
@Serializable internal data class GlyphReview(val glyph: String?) : NavKey
@Serializable internal data class Lesson(val id: String, val example: Int? = null) : NavKey
@Serializable internal data class Arrange(val id: String) : NavKey
@Serializable internal data object SearchGrammar : NavKey
@Serializable internal data object SearchKanji : NavKey
@Serializable internal data object SearchReview : NavKey

internal class StudyNavigator(
    private val stack: MutableList<NavKey>,
    private val writes: StudyWrites,
) {
    fun active(key: NavKey) = stack.lastOrNull() == key

    fun go(key: NavKey) {
        val previous = stack.indexOf(key)
        if (previous < 0) stack.add(key)
        else while (stack.lastIndex > previous) back()
    }

    fun back() {
        if (stack.size > 1) stack.removeAt(stack.lastIndex)
    }

    fun leave(key: NavKey) {
        if (active(key)) back()
    }

    suspend fun setCompleted(route: Chat, completed: Boolean) {
        val origin = stack.lastOrNull()
        if (origin != route) return
        val saved = writes.setCompleted(route.id, completed)
        // Reopening the same practice creates an equal key for a different visit.
        if (saved && completed && stack.lastOrNull() === origin) back()
    }

    fun openSource(id: String, line: Int?) {
        val lesson = io.github.miinhho.study.grammar.grammarLessonId(id)
        if (lesson == null) openChat(id, line) else go(Lesson(lesson, line))
    }

    fun openChat(id: String, line: Int? = null) {
        val previous = stack.lastOrNull { it is Chat && it.id == id } as? Chat
        val sameScreen = previous == stack.last()
        if (sameScreen && line == null) return
        if (stack.last() is Arrange && previous != null) {
            // Keep the exercise and its answer intact when comparing with the original dialogue.
            go(Chat(id, line, visit = previous.visit + 1))
        } else if (previous == null) {
            go(Chat(id, line))
        } else {
            go(previous)
            // Following a source link is an explicit seek, even for a repeated link.
            if (line != null) stack[stack.lastIndex] = previous.copy(line = line, visit = previous.visit + 1)
        }
        if (sameScreen && line != null) writes.position(id, line, 0) else writes.open(id, line)
    }
}
