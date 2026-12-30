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
private val boolean: Check = { it is Boolean }
private val duration = integer(0..600_000)
private val count = integer(0..1_000_000)
private val language = oneOf("en ja")
private const val screens = "practice_home books_home browse chat practice_search book_search folder calendar review settings"
private val common = mapOf<String, Check>(
    "schema_version" to integer(1..1),
    "app_version" to version,
    "build_number" to integer(1..Int.MAX_VALUE),
    "visit_id" to id,
    "event_id" to id,
    "view_no" to integer(1..Int.MAX_VALUE),
    "lang" to language,
    "screen" to oneOf(screens),
    "environment" to oneOf("production verification"),
    "product" to oneOf("study_android"),
)

private val bucket = oneOf("0 1 2-5 6-20 21+")
private val rank = oneOf("1 2-3 4+")
private val change = oneOf("changed unchanged error")
private val completion = oneOf("complete undo")
private val placement = oneOf("continue highlight spotlight")
private val age = oneOf("today week older")
private val syncPhase = oneOf(
    "disabled config_error sign_in signing_in no_account login_failed queued syncing invalid restore_applying " +
        "restore_incomplete waiting_for_pc sent synced read_failed timeout wrong_target oversized denied retry",
)
private val step = integer(1..1_000_000)
private val playback = mapOf("attempt_id" to id, "step" to step, "control" to oneOf("dialogue single repeat_start seek_play auto"))
private val selection = mapOf("selection_id" to id, "step" to step)
private val turn = mapOf("turn_id" to id)
private val grade = turn + ("attempt_id" to id)
private val query = mapOf("query_id" to id)
private val sync = mapOf("phase" to syncPhase, "invalid_document" to boolean)
private val speed: Check = {
    when (it) {
        is Float -> it == 0.8f || it == 1f || it == 1.2f
        is Double -> it == 0.8 || it == 1.0 || it == 1.2
        else -> false
    }
}

private val allowed = mapOf<String, Map<String, Check>>(
    "screen_viewed" to mapOf("from" to oneOf("$screens launch"), "entry" to oneOf("launch tab forward return restored language opt_in")),
    "screen_ready" to mapOf("state" to oneOf("content error empty missing"), "load_ms" to duration, "recovered" to boolean),

    "playback_requested" to playback + mapOf(
        "accepted" to boolean, "previous" to oneOf("idle loading playing paused ended"),
        "already_finished" to boolean, "speed" to speed, "same_line_retry" to boolean,
    ),
    "playback_started" to playback + mapOf(
        "signal" to oneOf("start range done"), "start_ms" to duration,
        "range_mode" to oneOf("dialogue single"), "loop_enabled" to boolean,
    ),
    "playback_ended" to playback + mapOf(
        "reason" to oneOf("done pause replaced selection navigation background engine_interrupt tts_error unknown"),
        "started" to boolean, "first_finish" to boolean, "elapsed_ms" to duration,
    ),
    "progress_checked" to playback + mapOf(
        "expected_new" to boolean, "player_has_line" to boolean,
        "room_result" to oneOf("added present missing error unknown"), "indicator" to oneOf("full partial not_observed"),
    ),
    "playback_session_summary" to mapOf(
        "segment_no" to count, "manual_starts" to count, "auto_advances" to count, "loop_cycles" to count,
        "unique_finished" to count, "total_lines" to count, "speed_changes" to count,
        "seeks" to count, "interruptions" to count, "auto_errors" to count,
    ),
    "masked_line_revealed" to emptyMap(),
    "completion_control_seen" to mapOf("action" to completion),
    "practice_completion_result" to mapOf(
        "action" to completion, "result" to change, "heard_fraction_bucket" to oneOf("0 1-49 50-99 100"),
    ),
    "bookmark_result" to mapOf("action" to oneOf("save remove unknown"), "result" to change),

    "expression_selected" to selection + mapOf(
        "method" to oneOf("tap range whole_line alternative accessibility"), "match" to oneOf("usage chunk manual none"),
        "effect" to oneOf("new same none"), "prior_selection_id" to id, "same_line_within_3s" to boolean,
    ),
    "expression_shown" to selection + mapOf(
        "meaning_kind" to oneOf("lexical sentence_translation hidden_manual empty"),
        "meaning_visible" to boolean, "show_ms" to duration,
    ),
    "meaning_exposed" to selection,
    "expression_ready" to selection + mapOf(
        "action" to oneOf("save add_example open retry"), "alternatives_bucket" to bucket, "ready_ms" to duration,
    ),
    "expression_action" to selection + mapOf(
        "attempt_id" to id, "action" to oneOf("save add_example open pick_folder retry checking"),
        "offered_action" to oneOf("save add_example open retry checking"),
        "accepted" to boolean, "requires_collect" to boolean,
    ),
    "collection_result" to selection + mapOf(
        "attempt_id" to id, "result" to oneOf("new_word new_example duplicate error"),
    ),
    "expression_closed" to selection + mapOf(
        "reason" to oneOf("dismiss back reselect playback navigate action unknown"), "visible_ms" to duration,
    ),

    "review_started" to mapOf(
        "scope" to oneOf("all folder"), "initial_queue_bucket" to bucket, "initial_state" to oneOf("card empty"),
    ),
    "review_card_shown" to turn + mapOf(
        "phase" to oneOf("new learning_1 learning_2 review relearning"),
        "seen_in_visit" to boolean, "answer_restored" to boolean,
    ),
    "review_answer_shown" to turn + mapOf(
        "via" to oneOf("card button"), "think_ms" to duration, "render_ms" to duration,
    ),
    "review_help_used" to turn + mapOf(
        "kind" to oneOf("reading_hint kanji pronunciation original learner_example"),
        "side" to oneOf("answer prompt"), "attempt_id" to id,
    ),
    "review_pronunciation_ended" to grade + ("result" to oneOf("done stopped error unknown")),
    "grade_requested" to grade + ("answer_visible_ms" to duration),
    "grade_result" to grade + ("result" to oneOf("saved stale not_due error")),
    "review_ended" to mapOf(
        "reason" to oneOf("queue_empty initial_empty back unknown"), "saved_count" to count,
        "completed_count" to count, "remaining_bucket" to bucket,
    ),

    "practice_offer_seen" to mapOf("placement" to placement, "rank_bucket" to rank, "offer_id" to id),
    "practice_opened" to mapOf(
        "placement" to oneOf("continue highlight spotlight list search source"), "offer_id" to id,
        "prior_progress" to oneOf("started new unknown"), "target" to oneOf("specific_line default"),
    ),
    "browse_changed" to mapOf(
        "scope" to oneOf("all category"), "filter" to oneOf("pending completed saved"),
        "order" to oneOf("default newest name"), "count_bucket" to bucket,
    ),
    "empty_state_seen" to mapOf("reason" to oneOf("waiting no_category_items no_completed no_saved all_done")),
    "empty_action" to mapOf("action" to oneOf("settings pending completed")),
    "search_results_shown" to query + mapOf(
        "scope" to oneOf("practice books"), "state" to oneOf("no_data results zero"),
        "count_bucket" to bucket, "render_ms" to duration,
    ),
    "search_result_opened" to query + mapOf(
        "kind" to oneOf("practice line folder word"), "rank_bucket" to rank, "follow_up" to boolean,
    ),
    "search_ended" to query + ("reason" to oneOf("edit clear open back unknown")),

    "folder_viewed" to mapOf("scope" to oneOf("all folder"), "order" to oneOf("name newest"), "empty" to boolean),
    "folder_action_result" to mapOf(
        "action" to oneOf("create delete add_member remove_member toggle"), "result" to change,
        "with_word" to boolean, "reversed_within_3s" to boolean,
    ),
    "word_surface_viewed" to mapOf(
        "surface" to oneOf("detail picker folder_choices"),
        "origin" to oneOf("chat snackbar folder search calendar detail unknown"),
    ),
    "source_followed" to mapOf("origin" to oneOf("word review calendar"), "target" to oneOf("original example practice")),
    "history_selected" to mapOf("via" to oneOf("day month_prev month_next today"), "age" to age, "has_records" to boolean),
    "history_opened" to mapOf("kind" to oneOf("collected practice graded"), "age" to age),

    "preference_result" to mapOf(
        "key" to oneOf("language theme translation furigana mask speed reduce_motion"),
        "result" to change, "reverted" to boolean,
    ),
    "generation_submission" to mapOf(
        "target_lang" to language, "changed_daily" to boolean, "changed_limit" to boolean,
        "result" to oneOf("cancelled saved resent error"),
    ),
    "sync_status_seen" to sync,
    "sync_action" to sync + mapOf("action" to oneOf("connect manual"), "entry" to oneOf("empty_shortcut settings")),
    "sign_in_result" to mapOf("result" to oneOf("success cancelled no_account failed")),
    "restore_action" to mapOf("action" to oneOf("confirm request cancel")),
    "restore_cancelled" to mapOf("reason" to oneOf("manual first_local_event")),
    "restore_state_seen" to mapOf(
        "state" to oneOf("available requested applying incomplete invalid cancelled applied finished empty"),
        "ready" to boolean,
    ),
    "feedback_action" to mapOf("action" to oneOf("dialog cancel handoff launch_error")),
    "source_link_action" to emptyMap(),
)

internal fun safeFields(event: String, props: Map<String, Any>): Map<String, Any>? {
    val schema = allowed[event] ?: return null
    val result = mutableMapOf<String, Any>()
    for ((key, valid) in common) {
        val value = props[key] ?: return null
        if (!valid(value)) return null
        result[key] = value
    }
    for ((key, valid) in schema) {
        val value = props[key] ?: continue
        if (valid(value)) result[key] = value
    }
    return result
}
