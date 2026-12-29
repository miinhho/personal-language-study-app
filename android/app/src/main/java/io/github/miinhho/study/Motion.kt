package io.github.miinhho.study

import androidx.lifecycle.viewmodel.navigation3.rememberViewModelStoreNavEntryDecorator
import androidx.navigation3.runtime.rememberSaveableStateHolderNavEntryDecorator
import androidx.compose.animation.ContentTransform
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.ui.unit.IntOffset

@androidx.compose.runtime.Composable
internal fun <T : Any> StudyNavigation(
    backStack: List<T>,
    onBack: () -> Unit,
    reduceMotion: Boolean,
    entryProvider: (T) -> androidx.navigation3.runtime.NavEntry<T>,
) {
    androidx.navigation3.ui.NavDisplay(
        backStack = backStack,
        onBack = onBack,
        entryDecorators = listOf(
            rememberSaveableStateHolderNavEntryDecorator(),
            rememberViewModelStoreNavEntryDecorator(),
        ),
        transitionSpec = { studyTransition(false, reduceMotion) },
        popTransitionSpec = { studyTransition(true, reduceMotion) },
        predictivePopTransitionSpec = { studyTransition(true, reduceMotion) },
        entryProvider = entryProvider,
    )
}

private fun studyTransition(back: Boolean, reduceMotion: Boolean): ContentTransform {
    if (reduceMotion) return EnterTransition.None togetherWith ExitTransition.None

    // NavDisplay keeps the deeper destination above its parent in both directions.
    val timing = tween<IntOffset>(durationMillis = 280, easing = FastOutSlowInEasing)
    val enter = slideInHorizontally(timing) { width -> if (back) -width / 5 else width }
    val exit = slideOutHorizontally(timing) { width -> if (back) width else -width / 5 }
    return enter togetherWith exit
}
