package io.github.miinhho.study.analytics

// Never forward an arbitrary SDK field, model, enum name or free-form string.
// Keep the vocabulary local to each action so a key such as "result" cannot
// be reused for an unrelated category of data.
private typealias Check = (Any) -> Boolean

private fun oneOf(values: String): Check {
    val allowed = values.split(' ').toSet()
    return { it is String && it in allowed }
}

private fun integer(range: IntRange): Check = {
    when (it) {
        is Int -> it in range
        is Long -> it in range.first.toLong()..range.last.toLong()
        else -> false
    }
}

private val idPattern = Regex("[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}")
private val versionPattern = Regex("(0|[1-9][0-9]{0,2})(\\.(0|[1-9][0-9]{0,2})){2}")
private val id: Check = { it is String && idPattern.matches(it) }
private val version: Check = { it is String && versionPattern.matches(it) }
private val common = mapOf<String, Check>(
    "schema_version" to integer(3..3),
    "app_version" to version,
    "environment" to oneOf("production verification"),
    "product" to oneOf("study_android"),
)

private val learningContext = common + mapOf("visit_id" to id, "lang" to oneOf("en ja"))

private val optionOrigin = oneOf("practice grammar books kanji")
private val kanjiFields = mapOf(
    "kanji_options_shown" to mapOf("origin" to optionOrigin),
    "kanji_detail_viewed" to mapOf("origin" to oneOf("practice grammar books kanji review"), "eligible" to oneOf("yes no")),
    "kanji_collection_result" to mapOf(
        "origin" to optionOrigin, "via" to oneOf("row detail"), "result" to oneOf("new_word new_example duplicate error"),
    ),
)

private val learningFields: Map<String, Map<String, Check>> = mapOf(
    "review_completed" to mapOf("review_type" to oneOf("word sentence kanji")),
    "sentence_checked" to mapOf("result" to oneOf("correct different"), "reset" to oneOf("yes no")),
    "grammar_resumed" to emptyMap(),
    "grammar_end_reached" to mapOf("entry" to oneOf("lesson example")),
    "grammar_navigated" to mapOf("direction" to oneOf("previous next")),
)

private val allowed = mapOf<String, Map<String, Check>>(
    "practice_opened" to mapOf("entry" to oneOf("learning completed")),
    "practice_completion_changed" to mapOf("state" to oneOf("completed reopened")),
    "grammar_opened" to mapOf("entry" to oneOf("lesson example")),
    "external_request" to mapOf(
        "operation" to oneOf(Operation.entries.joinToString(" ") { it.name.lowercase() }),
        "duration_ms" to integer(0..Int.MAX_VALUE), "result" to oneOf("success error timeout"),
    ),
    "playback_started" to mapOf("control" to oneOf("dialogue single repeat_start seek_play")),
    "expression_shown" to mapOf("meaning_kind" to oneOf("lexical sentence_translation hidden_manual empty")),
    "meaning_exposed" to emptyMap(),
    "collection_result" to mapOf("origin" to oneOf("practice grammar"),
        "item_type" to oneOf("word chunk manual"), "result" to oneOf("new_word new_example duplicate error")),
    "review_started" to mapOf("review_type" to oneOf("word sentence kanji")),
    "grade_result" to mapOf("review_type" to oneOf("word sentence kanji"),
        "rating" to integer(1..4), "result" to oneOf("saved stale not_due error")),
    "search_results_shown" to mapOf("scope" to oneOf("practice books kanji grammar"), "state" to oneOf("results zero")),
    "search_result_opened" to mapOf("scope" to oneOf("practice books kanji grammar")),
) + learningFields + kanjiFields

internal fun safeFields(event: String, props: Map<String, Any>): Map<String, Any>? {
    val schema = allowed[event] ?: return null
    val result = mutableMapOf<String, Any>()
    val context = if (event == "external_request") common else learningContext
    for ((key, valid) in context + schema) {
        val value = props[key] ?: return null
        if (!valid(value)) return null
        result[key] = value
    }
    return result
}
