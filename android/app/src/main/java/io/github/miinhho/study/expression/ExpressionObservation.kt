package io.github.miinhho.study.expression

import io.github.miinhho.study.analytics.ExpressionShown
import io.github.miinhho.study.analytics.MeaningExposed
import io.github.miinhho.study.analytics.StudyEvent

// The sheet can be visible before its scrollable definition enters the viewport.
internal class ExpressionObservation(private val send: (StudyEvent) -> Unit) {
    private var shown = false
    private var visible = false

    fun shown(manual: Boolean, wholeLine: Boolean, blank: Boolean) {
        if (shown) return
        shown = true
        val kind = when {
            manual && !wholeLine -> ExpressionShown.HiddenManual
            blank -> ExpressionShown.Empty
            manual -> ExpressionShown.SentenceTranslation
            else -> ExpressionShown.Lexical
        }
        send(kind)
    }

    fun visible() {
        if (visible) return
        visible = true
        send(MeaningExposed)
    }
}
