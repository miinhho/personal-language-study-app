package io.github.miinhho.study

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.lifecycle.viewmodel.compose.rememberViewModelStoreOwner
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.compose.LifecycleStartEffect
import androidx.navigation3.runtime.entryProvider
import androidx.navigation3.runtime.rememberNavBackStack
import io.github.miinhho.study.books.*
import io.github.miinhho.study.navigation.*
import io.github.miinhho.study.practice.PracticeScreen
import io.github.miinhho.study.practice.PracticeViewModel
import io.github.miinhho.study.ui.HomeFrame

@Composable
internal fun StudyApp(lang: String, reduceMotion: Boolean, model: StudyViewModel, connect: () -> Unit) {
    var books by rememberSaveable { mutableStateOf(false) }
    val tabs = rememberSaveableStateHolder()
    val filters = rememberSaveableStateHolder()
    val messages = remember { SnackbarHostState() }
    val writes = model.writes
    val data = model.queries
    LifecycleStartEffect(data, lang) {
        data.foreground?.start(lang)
        onStopOrDispose { data.foreground?.stop() }
    }
    LaunchedEffect(writes) { writes.messages.collect { messages.showSnackbar(it) } }

    key(lang) {
        val stack = rememberNavBackStack(Home)
        val nav = remember(stack, writes) { StudyNavigator(stack, writes) }
        var word by rememberSaveable { mutableStateOf<String?>(null) }
        var picker by rememberSaveable { mutableStateOf(false) }
        fun showWord(id: String) { picker = false; word = id }
        fun review(id: String?) = nav.go(Review(id))
        fun folder(id: String?) = nav.go(Folder(id))
        fun create(name: String, id: String?) = writes.createFolder(lang, name, id)
        fun settings() = nav.go(Preferences())

        StudyNavigation(
            reduceMotion = reduceMotion,
            backStack = stack,
            onBack = nav::back,
            entryProvider = entryProvider {
                entry<Home> { route ->
                    PageSurface({ nav.active(route) }) {
                        HomeFrame(lang, books, model::select, { books = it }, { nav.go(Search(books)) }, ::settings) {
                            tabs.SaveableStateProvider(lang + books) {
                                if (books) {
                                    val vm = viewModel(key = "books:$lang") { BooksViewModel(lang, data, studyClock) }
                                    TabContent(vm.state) {
                                        BooksScreen(it, ::folder, { nav.go(Calendar) }, ::review, ::create)
                                    }
                                } else {
                                    val vm = viewModel(key = "practice:$lang") { PracticeViewModel(lang, data, studyClock) }
                                    TabContent(vm.state) { state ->
                                        PracticeScreen(state, { nav.openChat(it) }, { nav.go(Preferences(sync = true)) }) { category, filter ->
                                            nav.go(Browse(category, filter))
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
                practiceEntries(lang, model, nav, filters, ::showWord) { picker = true; word = it }
                libraryEntries(lang, model, nav, ::showWord) {
                    books = true
                    nav.go(Home)
                }
                toolsEntries(lang, model, nav, ::showWord, connect)
            },
        )
        word?.let { id ->
            key(id) {
                val owner = rememberViewModelStoreOwner()
                val vm = viewModel(owner) { WordSheetViewModel(lang, data, id) }
                val state = remember(vm) { vm.state(snapshotFlow { picker }) }
                WordSheet(state, id, { picker = true }, { word = null },
                    nav::openChat, writes::toggleMembership, ::create)
            }
        }
    }
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) { SnackbarHost(messages) }
}

// The outgoing surface remains partly visible during a slide.
@Composable
internal fun PageSurface(active: () -> Boolean, content: @Composable () -> Unit) {
    val isActive by rememberUpdatedState(active)
    val surface = Modifier.fillMaxSize().pointerInput(Unit) {
        awaitPointerEventScope {
            while (true) {
                val event = awaitPointerEvent(PointerEventPass.Initial)
                if (!isActive()) event.changes.forEach { it.consume() }
            }
        }
    }
    Surface(surface, color = MaterialTheme.colorScheme.background, content = content)
}
