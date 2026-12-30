package io.github.miinhho.study.navigation

import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.SaveableStateHolder
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation3.runtime.EntryProviderScope
import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.PageSurface
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.chat.ChatScreen
import io.github.miinhho.study.chat.ChatViewModel
import io.github.miinhho.study.practice.BrowseRoute
import io.github.miinhho.study.practice.BrowseViewModel
import io.github.miinhho.study.practice.PracticeOpening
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
            var opened by rememberSaveable(route.visit) { mutableStateOf(false) }
            ScreenState(vm.state) { state ->
                if (state.practice?.id == id && !opened) {
                    LaunchedEffect(route) {
                        withFrameNanos { }
                        if (nav.active(route)) {
                            PracticeOpening.shown(id, route.line != null)
                            opened = true
                        }
                    }
                }
                ChatScreen(
                    state, id, route.line, { nav.leave(route) }, { writes.bookmark(id) },
                    { completed -> nav.setCompleted(route, completed) },
                    { line, offset, finished, check -> writes.position(id, line, offset, finished, check) },
                    { kind, line, source -> writes.log(id, kind, line, source) },
                    writes::collect, showWord, pickFolder,
                    { updated -> model.change(lang) { copy(speed = updated.speed) } }, { nav.go(Preferences()) }, vm::observeWord,
                )
            }
        }
    }
}
