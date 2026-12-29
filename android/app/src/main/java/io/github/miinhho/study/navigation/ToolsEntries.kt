package io.github.miinhho.study.navigation

import androidx.compose.runtime.*
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation3.runtime.EntryProviderScope
import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.PageSurface
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.books.BookSearchRoute
import io.github.miinhho.study.books.BookSearchViewModel
import io.github.miinhho.study.practice.PracticeSearchRoute
import io.github.miinhho.study.practice.PracticeSearchViewModel
import io.github.miinhho.study.search.SearchScreen
import io.github.miinhho.study.settings.SettingsScreen
import io.github.miinhho.study.settings.SettingsViewModel
import io.github.miinhho.study.sync.Sync
import io.github.miinhho.study.ui.TopBar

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
                    BookSearchRoute(vm, query, { nav.go(Folder(it)) }, showWord)
                } else {
                    val vm = viewModel { PracticeSearchViewModel(lang, data) }
                    PracticeSearchRoute(vm, query, nav::openChat, writes::bookmark)
                }
            }
        }
    }
    entry<Preferences> { route ->
        PageSurface({ nav.active(route) }) {
            val vm = viewModel { SettingsViewModel(lang, data, model.settingsFor(lang), model.theme) }
            ScreenState(vm.state, loading = { TopBar("학습 설정", { nav.leave(route) }) }) { state ->
                val status by Sync.status.collectAsStateWithLifecycle()
                val uid by Sync.setupUid.collectAsStateWithLifecycle()
                SettingsScreen(state, status, { nav.leave(route) }, { model.change(lang, it) },
                    writes::submitGeneration, connect, uid, canConnect = Sync.canConnect,
                    changeTheme = model::selectTheme, openSync = route.sync)
            }
        }
    }
}
