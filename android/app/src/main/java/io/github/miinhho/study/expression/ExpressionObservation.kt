package io.github.miinhho.study.expression

// The sheet can be visible before its scrollable definition enters the viewport.
internal class ExpressionObservation(private val send: (String, Array<out Pair<String, Any>>) -> Unit) {
    private var shown = false
    private var visible = false

    fun shown(manual: Boolean, wholeLine: Boolean, blank: Boolean) {
        if (shown) return
        shown = true
        val kind = when {
            manual && !wholeLine -> "hidden_manual"
            blank -> "empty"
            manual -> "sentence_translation"
            else -> "lexical"
        }
        send("expression_shown", arrayOf("meaning_kind" to kind))
    }

    fun visible() {
        if (visible) return
        visible = true
        send("meaning_exposed", emptyArray())
    }
}
