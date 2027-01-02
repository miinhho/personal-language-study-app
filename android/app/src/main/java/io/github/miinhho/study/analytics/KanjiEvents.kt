package io.github.miinhho.study.analytics

import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.serialization.Serializable

@Serializable
internal enum class KanjiOrigin(val wire: String) {
    Practice("practice"), Grammar("grammar"), Books("books"), Kanji("kanji"), Review("review"),
}

internal sealed interface KanjiEvent : StudyEvent {
    fun fields(): Payload

    data class Shown(val origin: KanjiOrigin) : KanjiEvent {
        override fun fields() = Payload("kanji_options_shown", mapOf("origin" to origin.wire))
    }

    data class Detail(val origin: KanjiOrigin, val eligible: Boolean) : KanjiEvent {
        override fun fields() = Payload("kanji_detail_viewed", mapOf(
            "origin" to origin.wire, "eligible" to if (eligible) "yes" else "no",
        ))
    }

    data class Result(val origin: KanjiOrigin, val detail: Boolean, val outcome: CollectionOutcome) : KanjiEvent {
        override fun fields() = Payload("kanji_collection_result", mapOf(
            "origin" to origin.wire, "via" to if (detail) "detail" else "row", "result" to outcome.wire,
        ))
    }
}

// One opaque token for a word's visible choices, including saves from a child detail.
// The original consent epoch also gates delayed writes and restored navigation.
@Serializable
internal data class KanjiAttribution(val id: String, val epoch: Long, val origin: KanjiOrigin)

internal class KanjiExposure(
    private val visit: UxContext,
    private val origin: KanjiOrigin,
    private val seen: androidx.compose.runtime.MutableState<Boolean> = mutableStateOf(false),
) {
    val attribution = KanjiAttribution(visit.visitId, visit.epoch, origin)

    fun visible() {
        if (seen.value) return
        seen.value = true
        visit.emit(KanjiEvent.Shown(origin))
    }

    fun result(detail: Boolean, outcome: CollectionOutcome) =
        visit.emit(KanjiEvent.Result(origin, detail, outcome))

    fun detail(eligible: Boolean) = visit.emit(KanjiEvent.Detail(origin, eligible))
}

@Composable
internal fun kanjiExposure(origin: KanjiOrigin?, key: Any?): KanjiExposure? {
    val enabled by Ux.enabled.collectAsStateWithLifecycle()
    val saving by Ux.saving.collectAsStateWithLifecycle()
    if (!enabled || saving) return null
    val id = rememberSaveable(key) { Ux.id() }
    val visit = Ux.visit("ja", id) ?: return null
    val seen = androidx.compose.runtime.key(visit.epoch, id) { rememberSaveable { mutableStateOf(false) } }
    return origin?.let { KanjiExposure(visit, it, seen) }
}

@Composable
internal fun kanjiDetailExposure(
    attribution: KanjiAttribution?,
    reviewing: Boolean,
    eligible: Boolean,
    active: Boolean,
): KanjiExposure? {
    val enabled by Ux.enabled.collectAsStateWithLifecycle()
    val saving by Ux.saving.collectAsStateWithLifecycle()
    if (!enabled || saving) return null
    val id = attribution?.id ?: rememberSaveable { Ux.id() }
    val visit = Ux.visit("ja", id) ?: return null
    if (attribution != null && visit.epoch != attribution.epoch) return null
    val origin = attribution?.origin ?: if (reviewing) KanjiOrigin.Review else KanjiOrigin.Kanji
    val exposure = KanjiExposure(visit, origin)
    var announced by androidx.compose.runtime.key(visit.epoch, id) { rememberSaveable { mutableStateOf(false) } }
    if (!active) return null
    if (!announced) SideEffect {
        announced = true
        exposure.detail(eligible)
    }
    return exposure
}
