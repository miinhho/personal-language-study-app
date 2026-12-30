package io.github.miinhho.study.practice

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.withFrameNanos
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.search.rankBucket

// Opening writes firstAt before chat may even load. Capture the previous
// state at selection, then emit only when matching content is actually shown.
// The internal practice key is only used for this main-thread handoff.
internal object PracticeOpening {
    private data class Request(val key: String, val placement: String, val started: Boolean, val offer: String?)
    private var pending: Request? = null

    fun request(key: String, placement: String, started: Boolean, offer: String? = null) {
        pending = Request(key, placement, started, offer)
    }

    fun shown(key: String, targetLine: Boolean) {
        val context = Ux.snapshot()
        if (context.screen != "chat") return
        val selected = pending?.takeIf { it.key == key }
        pending = null
        val progress = when (selected?.started) {
            true -> "started"
            false -> "new"
            null -> "unknown"
        }
        context.emit(
            "practice_opened", "placement" to (selected?.placement ?: "source"),
            "prior_progress" to progress, "offer_id" to selected?.offer,
            "target" to if (targetLine) "specific_line" else "default",
        )
    }
}

internal class PracticeOffer(
    private val placement: String,
    private val index: Int,
) {
    private var visit: String? = null
    private var offer: String? = null

    fun seen(): String? {
        val context = Ux.snapshot()
        if (context.screen != (if (placement == "spotlight") "browse" else "practice_home")) return null
        if (visit != context.visitId) {
            visit = context.visitId
            offer = Ux.id()
            context.emit(
                "practice_offer_seen", "placement" to placement, "rank_bucket" to rankBucket(index),
                "offer_id" to offer,
            )
        }
        return offer
    }

    fun select(key: String, started: Boolean) {
        PracticeOpening.request(key, placement, started, seen())
    }
}

@Composable
internal fun BrowseShown(selection: BrowseSelection, count: Int) {
    LaunchedEffect(selection) {
        withFrameNanos { }
        val context = Ux.snapshot()
        if (context.screen == "browse") {
            context.emit(
                "browse_changed", "scope" to if (selection.category == null) "all" else "category",
                "filter" to when (selection.tab) {
                    1 -> "completed"
                    2 -> "saved"
                    else -> "pending"
                },
                "order" to selection.order.name.lowercase(), "count_bucket" to Ux.bucket(count),
            )
        }
    }
}
