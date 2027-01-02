package io.github.miinhho.study.analytics

internal sealed interface LearningEvent : StudyEvent {
    fun fields(): Payload
}

internal data class ReviewCompleted(val start: VisitStart) : LearningEvent {
    override fun fields() = Payload("review_completed", mapOf("review_type" to requireNotNull(start.reviewType)))
}

internal data class SentenceChecked(val matched: Boolean, val reset: Boolean) : LearningEvent {
    override fun fields() = Payload("sentence_checked", mapOf(
        "result" to if (matched) "correct" else "different",
        "reset" to if (reset) "yes" else "no",
    ))
}

internal data object GrammarResumed : LearningEvent {
    override fun fields() = Payload("grammar_resumed")
}

internal data class GrammarEndReached(val example: Boolean) : LearningEvent {
    override fun fields() = Payload("grammar_end_reached", mapOf("entry" to if (example) "example" else "lesson"))
}

internal data class GrammarNavigated(val forward: Boolean) : LearningEvent {
    override fun fields() = Payload("grammar_navigated", mapOf("direction" to if (forward) "next" else "previous"))
}
