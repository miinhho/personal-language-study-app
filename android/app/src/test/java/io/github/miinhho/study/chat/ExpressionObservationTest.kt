package io.github.miinhho.study.chat

import io.github.miinhho.study.expression.ExpressionObservation
import io.github.miinhho.study.analytics.ExpressionShown
import io.github.miinhho.study.analytics.MeaningExposed
import io.github.miinhho.study.analytics.StudyEvent
import org.junit.Assert.assertEquals
import org.junit.Test

class ExpressionObservationTest {
    @Test fun aDefinitionMayEnterTheViewportAfterTheSheetIsShown() {
        val events = mutableListOf<StudyEvent>()
        val observation = ExpressionObservation { events.add(it) }
        repeat(2) { observation.shown(false, false, false) }
        assertEquals(listOf(ExpressionShown.Lexical), events)
        repeat(2) { observation.visible() }
        assertEquals(listOf(ExpressionShown.Lexical, MeaningExposed), events)
    }
}
