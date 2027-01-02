package io.github.miinhho.study.analytics

// Only finite choices leave a feature. The SDK allowlist checks the enriched payload separately.
internal sealed interface StudyEvent
internal enum class VisitStart(val reviewType: String? = null) : StudyEvent {
    Practice, Revisit, Grammar, GrammarExample, Review("word"), Sentence("sentence"), Kanji("kanji"),
}
internal data class CompletionChanged(val completed: Boolean) : StudyEvent
internal data class Collected(val outcome: CollectionOutcome, val origin: String, val kind: String) : StudyEvent
internal data class Graded(val outcome: GradeOutcome, val type: String, val rating: Int) : StudyEvent
internal data class LanguageChanged(val target: String, val durationMs: Int, val success: Boolean) : StudyEvent
internal enum class PlaybackControl(val wire: String) : StudyEvent {
    Dialogue("dialogue"), Single("single"), RepeatStart("repeat_start"), SeekPlay("seek_play"),
}
internal enum class ExpressionShown(val wire: String) : StudyEvent {
    Lexical("lexical"), SentenceTranslation("sentence_translation"), HiddenManual("hidden_manual"), Empty("empty"),
}
internal data object MeaningExposed : StudyEvent
internal enum class CollectionOutcome(val wire: String) {
    NewWord("new_word"), NewExample("new_example"), Duplicate("duplicate"), Error("error"),
}
internal enum class GradeOutcome(val wire: String) {
    Saved("saved"), Stale("stale"), NotDue("not_due"), Error("error"),
}
internal enum class SearchScope(val wire: String) { Practice("practice"), Books("books"), Kanji("kanji"), Grammar("grammar") }
internal data class SearchResultsShown(val scope: SearchScope, val empty: Boolean) : StudyEvent
internal data class SearchResultOpened(val scope: SearchScope) : StudyEvent

internal data class Payload(val name: String, val fields: Map<String, Any> = emptyMap())

internal fun StudyEvent.payload(): Payload = when (this) {
    is VisitStart -> when (this) {
        VisitStart.Practice, VisitStart.Revisit -> Payload("practice_opened",
            mapOf("entry" to if (this == VisitStart.Practice) "learning" else "completed"))
        VisitStart.Grammar, VisitStart.GrammarExample -> Payload("grammar_opened",
            mapOf("entry" to if (this == VisitStart.Grammar) "lesson" else "example"))
        VisitStart.Review, VisitStart.Sentence, VisitStart.Kanji ->
            Payload("review_started", mapOf("review_type" to requireNotNull(reviewType)))
    }
    is LearningEvent -> fields()
    is KanjiEvent -> fields()
    is CompletionChanged -> Payload("practice_completion_changed",
        mapOf("state" to if (completed) "completed" else "reopened"))
    is LanguageChanged -> Payload("language_switched", mapOf(
        "target" to target, "duration_ms" to durationMs, "result" to if (success) "ready" else "error",
    ))
    MeaningExposed -> Payload("meaning_exposed")
    is PlaybackControl -> Payload("playback_started", mapOf("control" to wire))
    is ExpressionShown -> Payload("expression_shown", mapOf("meaning_kind" to wire))
    is Collected -> Payload("collection_result", mapOf(
        "result" to outcome.wire, "origin" to origin, "item_type" to kind,
    ))
    is Graded -> Payload("grade_result", mapOf(
        "result" to outcome.wire, "review_type" to type, "rating" to rating,
    ))
    is SearchResultsShown -> Payload("search_results_shown", mapOf(
        "scope" to scope.wire, "state" to if (empty) "zero" else "results",
    ))
    is SearchResultOpened -> Payload("search_result_opened", mapOf("scope" to scope.wire))
}
