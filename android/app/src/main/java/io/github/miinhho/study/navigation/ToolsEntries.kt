package io.github.miinhho.study.navigation

import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation3.runtime.EntryProviderScope
import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.PageSurface
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.analytics.rememberLanguageSwitch
import io.github.miinhho.study.books.BookSearchRoute
import io.github.miinhho.study.books.BookSearchViewModel
import io.github.miinhho.study.practice.PracticeSearchRoute
import io.github.miinhho.study.practice.PracticeSearchViewModel
import io.github.miinhho.study.search.SearchScreen
import io.github.miinhho.study.settings.SettingsContent
import io.github.miinhho.study.settings.SettingsRoute
import io.github.miinhho.study.settings.SettingsViewModel
import io.github.miinhho.study.settings.RestoreRoute
import io.github.miinhho.study.sync.Sync

internal fun EntryProviderScope<NavKey>.toolsEntries(
    lang: String,
    model: StudyViewModel,
    nav: StudyNavigator,
    showWord: (String) -> Unit,
    connect: () -> Unit,
) {
    val data = model.queries
    val writes = model.writes
    entry<Search> { route ->
        PageSurface({ nav.active(route) }) {
            SearchScreen(route.books, { nav.leave(route) }) { query ->
                if (route.books) {
                    val vm = viewModel { BookSearchViewModel(lang, data) }
                    BookSearchRoute(vm, query.value, { nav.go(Folder(it)) }, showWord)
                } else {
                    val vm = viewModel { PracticeSearchViewModel(lang, data) }
                    PracticeSearchRoute(vm, query.value, nav::openChat, writes::bookmark)
                }
            }
        }
    }
    entry<Preferences> { route ->
        PageSurface({ nav.active(route) }) {
            var editing by rememberSaveable { mutableStateOf(lang) }
            val timing = rememberLanguageSwitch()
            val vm = viewModel {
                SettingsViewModel(data, model.settingsFor("en"), model.settingsFor("ja"), model.theme)
            }
            SettingsRoute(vm.state, { nav.leave(route) }, editing) { state ->
                SideEffect { timing.ready(state.lang, true) }
                val status by Sync.status.collectAsStateWithLifecycle()
                SettingsContent(state, status, { model.change(state.lang, it) },
                    writes::submitGeneration, connect,
                    changeTheme = model::selectTheme, openSync = route.sync,
                    language = { next ->
                        if (next != editing) {
                            timing.start(next, "settings")
                            editing = next
                        }
                    },
                ) {
                    RestoreRoute(model.restore, status, writes::requestRestore, writes::cancelRestore)
                }
            }
        }
    }
}
