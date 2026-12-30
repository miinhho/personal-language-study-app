package io.github.miinhho.study.chat

import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertSame
import org.junit.Test

class ExpressionObservationTest {
    private var clock = 100L
    private val events = mutableListOf<Pair<String, Map<String, Any?>>>()
    private fun observation() = ExpressionObservation({ clock }) { name, properties ->
        events.add(name to properties.toMap())
    }

    @Test
    fun repeatedTapKeepsTheSameSelectionAndWholeLineStartsANewOne() {
        val usage = Usage(0, 6, "secret", "secret", "secret-sense", "secret-meaning")
        val practice = Practice("secret-id", "en", "", "", "", 1, listOf(Line(false, "secret!", "", listOf(usage))))
        val source = Source(practice.id, 0, usage)
        val history = SelectionHistory(::observation)
        val selection = checkNotNull(history.select(practice, null, source, "tap"))
        val initial = checkNotNull(selection.observation)
        initial.meaningVisible()
        initial.shown("lexical")
        assertSame(selection, history.select(practice, selection, source, "tap"))
        clock += 2_900
        val next = history.select(practice, selection, practice.wholeLine(0), "whole_line")
        checkNotNull(next?.observation).shown("sentence_translation")
        val selected = events.filter { it.first == "expression_selected" }.map { it.second }
        assertEquals(listOf("new", "same", "new"), selected.map { it["effect"] })
        assertEquals(selected.first()["selection_id"], selected.last()["prior_selection_id"])
        assertNotEquals(selected.first()["selection_id"], selected.last()["selection_id"])
        assertEquals(true, selected.last()["same_line_within_3s"])
        assertEquals(2, events.count { it.first == "expression_shown" })
        assertEquals("reselect", events.single { it.first == "expression_closed" }.second["reason"])
        assertFalse(events.toString().contains("secret"))
    }

    @Test
    fun readyAndMeaningAreIndependentAndRecompositionDoesNotDuplicateThem() {
        val event = observation()
        event.ready(CollectionAction.Retry, 2)
        assertEquals(0, events.size)
        repeat(2) {
            event.shown("lexical")
            event.meaningVisible()
            event.ready(CollectionAction.Retry, 2)
        }
        event.action(CollectionTarget(CollectionAction.Retry), picker = false, accepted = true)
        event.ready(CollectionAction.Checking, 2)
        event.ready(CollectionAction.Save, 2)
        assertEquals(
            listOf("expression_shown", "expression_ready", "meaning_exposed", "expression_action", "expression_ready"),
            events.map { it.first },
        )
        assertEquals(false, events.first().second["meaning_visible"])
        assertEquals("save", events.last().second["action"])
    }

    @Test
    fun backgroundTimeIsExcludedAndDisposeDoesNotCloseTheSheetTwice() {
        val event = observation()
        event.shown("hidden_manual")
        clock += 300
        event.pause()
        clock += 8000
        event.resume()
        clock += 200
        event.close("dismiss")
        event.close("unknown")
        assertEquals(500L, events.single { it.first == "expression_closed" }.second["visible_ms"])
    }

    @Test
    fun existingFolderChoiceDoesNotCollectAndLateResultKeepsOriginalAttempt() {
        val event = observation()
        val known = CollectionTarget(CollectionAction.AddExample, "secret-id")
        event.action(known, picker = true, accepted = true)
        assertEquals(false, events.last().second["requires_collect"])
        val saved = event.action(known, picker = false, accepted = true)
        val request = events.last().second
        assertEquals(true, request["requires_collect"])
        event.close("back")
        saved("new_example")
        val result = events.single { it.first == "collection_result" }.second
        assertEquals(request["attempt_id"], result["attempt_id"])
        assertEquals(request["selection_id"], result["selection_id"])
        assertEquals("new_example", result["result"])
        assertFalse(events.toString().contains("secret-id"))
    }
}
