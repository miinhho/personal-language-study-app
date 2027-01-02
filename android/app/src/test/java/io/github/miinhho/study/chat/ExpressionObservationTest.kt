package io.github.miinhho.study.chat

import io.github.miinhho.study.expression.ExpressionObservation
import org.junit.Assert.assertEquals
import org.junit.Test

class ExpressionObservationTest {
    @Test fun aDefinitionMayEnterTheViewportAfterTheSheetIsShown() {
        val events = mutableListOf<String>()
        val observation = ExpressionObservation { name, _ -> events.add(name) }
        repeat(2) { observation.shown(false, false, false) }
        assertEquals(listOf("expression_shown"), events)
        repeat(2) { observation.visible() }
        assertEquals(listOf("expression_shown", "meaning_exposed"), events)
    }
}
