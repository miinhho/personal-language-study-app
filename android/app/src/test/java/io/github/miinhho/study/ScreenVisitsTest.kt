package io.github.miinhho.study

import io.github.miinhho.study.books.FolderUiState
import io.github.miinhho.study.chat.ChatUiState
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.navigation.Chat
import io.github.miinhho.study.navigation.Folder
import io.github.miinhho.study.navigation.Home
import io.github.miinhho.study.navigation.Preferences
import io.github.miinhho.study.navigation.Review
import io.github.miinhho.study.review.ReviewUiState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class ScreenVisitsTest {
    @Test
    fun aSeekOrRotationKeepsTheVisitButPoppingAndReopeningStartsAnother() {
        val visits = ScreenVisits()
        val home = visits.select(listOf(Home), "ja", false, false)
        assertEquals("launch", home.entry)
        val route = listOf(Home, Chat("one", null))
        val chat = visits.select(route, "ja", false, false)
        assertEquals("forward", chat.entry)
        assertEquals(chat.id, visits.select(route, "ja", false, true).id)
        val seek = listOf(Home, Chat("one", 4, 1))
        assertEquals(chat.id, visits.select(seek, "ja", false, false).id)
        visits.select(seek + Preferences(), "ja", false, false)
        val back = visits.select(seek, "ja", false, false)
        assertEquals("return", back.entry)
        assertEquals(chat.id, back.id)
        assertEquals(home.id, visits.select(listOf(Home), "ja", false, false).id)
        assertNotEquals(chat.id, visits.select(route, "ja", false, false).id)
        val restored = ScreenVisits().select(route, "ja", false, true)
        assertEquals("restored", restored.entry)
        assertNotEquals(chat.id, restored.id)
    }

    @Test
    fun homeTabAndLanguageChangesGiveDistinctVisits() {
        val visits = ScreenVisits()
        val practice = visits.select(listOf(Home), "en", false, false)
        val books = visits.select(listOf(Home), "en", true, false)
        assertEquals("tab", books.entry)
        assertNotEquals(practice.id, books.id)
        val japanese = visits.select(listOf(Home), "ja", true, false)
        assertEquals("language", japanese.entry)
        assertNotEquals(books.id, japanese.id)
    }

    @Test
    fun missingFolderDiffersFromEmptyCollectionAndFinishedReviewDiffersFromEmptyQueue() {
        val empty = FolderUiState(null, emptyList())
        assertEquals("empty", readyState(empty, Folder(null)))
        assertEquals("missing", readyState(empty, Folder("absent")))
        assertEquals("missing", readyState(ChatUiState(null, null, Settings()), Chat("absent", null)))
        assertEquals("empty", readyState(ReviewUiState.Complete(0, false), Review(null)))
        assertEquals("content", readyState(ReviewUiState.Complete(2, false), Review(null)))
    }
}
