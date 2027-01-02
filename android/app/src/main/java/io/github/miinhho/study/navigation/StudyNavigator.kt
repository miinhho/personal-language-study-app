package io.github.miinhho.study.navigation

import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.analytics.KanjiAttribution
import io.github.miinhho.study.StudyWrites
import kotlinx.serialization.Serializable

@Serializable internal data object Home : NavKey
@Serializable internal data class Browse(val category: String?, val filter: Int) : NavKey
@Serializable internal data class Chat(val id: String, val line: Int?, val visit: Int = 0) : NavKey
@Serializable internal data class Folder(val id: String?) : NavKey
@Serializable internal data object Calendar : NavKey
@Serializable internal data class Review(val folderId: String?, val folderName: String? = null) : NavKey
@Serializable internal data class Search(val books: Boolean) : NavKey
@Serializable internal data class Preferences(val sync: Boolean = false) : NavKey

@Serializable internal data class WordDetail(val id: String, val reviewing: Boolean, val visit: Int = 0) : NavKey
@Serializable internal data class Glyph(val glyph: String, val reviewing: Boolean = false, val source: Source? = null) : NavKey {
    // Restore attribution with the destination without changing back-stack identity.
    var attribution: KanjiAttribution? = null
}
@Serializable internal data class GlyphReview(val glyph: String?) : NavKey
@Serializable internal data class Lesson(val id: String, val example: Int? = null, val visit: Int = 0) : NavKey
@Serializable internal data object SentenceSession : NavKey
@Serializable internal data object SearchGrammar : NavKey
@Serializable internal data object SearchKanji : NavKey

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

    suspend fun setCompleted(route: Chat, completed: Boolean, context: io.github.miinhho.study.analytics.UxContext? = null) {
        val origin = stack.lastOrNull()
        if (origin != route) return
        val saved = writes.setCompleted(route.id, completed, context)
        // Reopening the same practice creates an equal key for a different visit.
        if (saved && completed && stack.lastOrNull() === origin) back()
    }

    fun openSource(id: String, line: Int?) {
        val lesson = io.github.miinhho.study.textbook.grammarLessonId(id)
        if (lesson == null) openChat(id, line) else openLesson(lesson, line)
    }

    // Returning to an existing source must never discard a question or its revealed answer.
    private fun sessionAbove(source: NavKey): Boolean =
        stack.indexOfLast { it is Review || it is GlyphReview || it == SentenceSession } > stack.lastIndexOf(source)

    fun openWord(id: String) {
        val reviewing = stack.lastOrNull() is Review || stack.lastOrNull() == SentenceSession
        val previous = stack.lastOrNull { it is WordDetail && it.id == id && it.reviewing == reviewing } as? WordDetail
        if (previous == null) go(WordDetail(id, reviewing))
        else if (sessionAbove(previous)) go(previous.copy(visit = previous.visit + 1))
        else go(previous)
    }

    fun openGlyph(value: String, source: Source? = null, attribution: KanjiAttribution? = null) {
        val reviewing = stack.lastOrNull { it is GlyphReview } as? GlyphReview
        val inReview = reviewing != null && (reviewing.glyph == value || Glyph(value, reviewing = true) in stack)
        val route = Glyph(value, reviewing = inReview, source = if (inReview) null else source?.identity)
        if (!inReview) route.attribution = attribution
        go(route)
    }

    fun reviewGlyph(route: Glyph, value: String?) {
        if (!active(route)) return
        val ongoing = stack.lastOrNull { it is GlyphReview }
        if (route.reviewing && ongoing != null) go(ongoing) else go(GlyphReview(value))
    }

    fun openLesson(id: String, example: Int? = null) {
        val previous = stack.lastOrNull { it is Lesson && it.id == id && it.example == example } as? Lesson
        if (previous == null) go(Lesson(id, example))
        else if (sessionAbove(previous)) go(previous.copy(visit = previous.visit + 1))
        else go(previous)
    }

    fun openChat(id: String, line: Int? = null) {
        val previous = stack.lastOrNull { it is Chat && it.id == id } as? Chat
        val sameScreen = previous == stack.last()
        if (sameScreen && line == null) return
        if (previous != null && sessionAbove(previous)) {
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
