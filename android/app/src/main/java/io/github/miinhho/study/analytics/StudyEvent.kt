package io.github.miinhho.study.analytics

// Only finite choices leave a feature. The SDK allowlist checks the enriched payload separately.
internal sealed interface StudyEvent
internal enum class VisitStart : StudyEvent { Practice, Review }
internal enum class PlaybackControl(val wire: String) : StudyEvent {
    Dialogue("dialogue"), Single("single"), RepeatStart("repeat_start"), SeekPlay("seek_play"),
}
internal enum class ExpressionShown(val wire: String) : StudyEvent {
    Lexical("lexical"), SentenceTranslation("sentence_translation"), HiddenManual("hidden_manual"), Empty("empty"),
}
internal data object MeaningExposed : StudyEvent
internal enum class CollectionOutcome(val wire: String) : StudyEvent {
    NewWord("new_word"), NewExample("new_example"), Duplicate("duplicate"), Error("error"),
}
internal enum class GradeOutcome(val wire: String) : StudyEvent {
    Saved("saved"), Stale("stale"), NotDue("not_due"), Error("error"),
}
internal enum class SearchScope(val wire: String) { Practice("practice"), Books("books") }
internal data class SearchResultsShown(val scope: SearchScope, val empty: Boolean) : StudyEvent
internal data class SearchResultOpened(val scope: SearchScope) : StudyEvent

internal data class Payload(val name: String, val fields: Map<String, String> = emptyMap())

internal fun StudyEvent.payload(): Payload = when (this) {
    VisitStart.Practice -> Payload("practice_opened")
    VisitStart.Review -> Payload("review_started")
    MeaningExposed -> Payload("meaning_exposed")
    is PlaybackControl -> Payload("playback_started", mapOf("control" to wire))
    is ExpressionShown -> Payload("expression_shown", mapOf("meaning_kind" to wire))
    is CollectionOutcome -> Payload("collection_result", mapOf("result" to wire))
    is GradeOutcome -> Payload("grade_result", mapOf("result" to wire))
    is SearchResultsShown -> Payload("search_results_shown", mapOf(
        "scope" to scope.wire, "state" to if (empty) "zero" else "results",
    ))
    is SearchResultOpened -> Payload("search_result_opened", mapOf("scope" to scope.wire))
}
