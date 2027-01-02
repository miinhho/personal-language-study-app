package io.github.miinhho.study.navigation

import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.SaveableStateHolder
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation3.runtime.EntryProviderScope
import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.PageSurface
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.analytics.LocalStudyVisit
import io.github.miinhho.study.analytics.VisitStart
import io.github.miinhho.study.analytics.studyVisit
import io.github.miinhho.study.chat.ChatScreen
import io.github.miinhho.study.chat.ChatViewModel
import io.github.miinhho.study.practice.BrowseRoute
import io.github.miinhho.study.practice.BrowseViewModel
import io.github.miinhho.study.studyClock

internal fun EntryProviderScope<NavKey>.practiceEntries(
    lang: String,
    model: StudyViewModel,
    nav: StudyNavigator,
    filters: SaveableStateHolder,
    showWord: (String) -> Unit,
    pickFolder: (String) -> Unit,
) {
    val data = model.queries
    val writes = model.writes
    entry<Browse> { route ->
        PageSurface({ nav.active(route) }) {
            val vm = viewModel { BrowseViewModel(lang, data, studyClock) }
            val content = @Composable {
                BrowseRoute(vm, route.category, route.filter, { nav.leave(route) }, { nav.openChat(it) },
                    writes::bookmark, { nav.go(Search(false)) })
            }
            if (route.filter == 0) filters.SaveableStateProvider("$lang:${route.category}", content)
            else content()
        }
    }
    entry<Chat> { route ->
        PageSurface({ nav.active(route) }) {
            val id = route.id
            val vm = viewModel { ChatViewModel(lang, id, data, model.settingsFor(lang)) }
            ScreenState(vm.state) { state ->
                val entry = if (state.progress?.completedAt == null) VisitStart.Practice else VisitStart.Revisit
                val visit = studyVisit(lang, entry, nav.active(route) && state.practice?.id == id)
                CompositionLocalProvider(LocalStudyVisit provides visit) {
                    ChatScreen(
                        state, id, route.line, { nav.leave(route) }, { writes.bookmark(id) },
                        { completed -> nav.setCompleted(route, completed, visit) },
                        { line, offset, finished -> writes.position(id, line, offset, finished) },
                        { kind, line, source -> writes.log(id, kind, line, source) },
                        { writes.collect(it, visit) }, showWord, pickFolder,
                        { model.change(lang, it) }, { nav.go(Preferences()) }, vm::observeWord,
                    )
                }
            }
        }
    }
}
