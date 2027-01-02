package io.github.miinhho.study.analytics

import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle

internal val LocalStudyVisit = compositionLocalOf<UxContext?> { null }

// Only destinations with study content allocate a visit. Recomposition, rotation and
// returning from settings must not turn one practice into several funnel entries.
@Composable
internal fun studyVisit(
    lang: String,
    event: VisitStart,
    active: Boolean,
    analytics: AnalyticsConsent = Ux,
    completion: StudyEvent? = null,
): UxContext? {
    val enabled by analytics.enabled.collectAsStateWithLifecycle()
    val saving by analytics.saving.collectAsStateWithLifecycle()
    if (!enabled || saving) return null
    val id = rememberSaveable(lang) { analytics.id() }
    val visit = analytics.visit(lang, id)?.copy(start = event) ?: return null
    var announced by rememberSaveable(id) { mutableLongStateOf(-1L) }
    if (active && announced != visit.epoch) SideEffect {
        visit.emit(event)
        announced = visit.epoch
    }
    var completed by rememberSaveable(id, visit.epoch) { mutableStateOf(false) }
    if (!active && completion != null && !completed && announced == visit.epoch) SideEffect {
        visit.emit(completion)
        completed = true
    }
    return visit.takeIf { active }
}
