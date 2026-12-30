package io.github.miinhho.study

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.lifecycle.viewmodel.compose.rememberViewModelStoreOwner
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.compose.LifecycleStartEffect
import androidx.navigation3.runtime.NavKey
import androidx.navigation3.runtime.entryProvider
import androidx.navigation3.runtime.rememberNavBackStack
import io.github.miinhho.study.books.*
import io.github.miinhho.study.analytics.Ux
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
        val reviewBack = remember { mutableMapOf<Review, () -> Unit>() }
        var word by rememberSaveable { mutableStateOf<String?>(null) }
        var picker by rememberSaveable { mutableStateOf(false) }
        fun showWord(id: String) { picker = false; word = id }
        fun review(id: String?) = nav.go(Review(id))
        fun folder(id: String?) = nav.go(Folder(id))
        fun create(name: String, id: String?) = writes.createFolder(lang, name, id)
        fun settings() = nav.go(Preferences())

        val path = stack.toList()
        val current = path.last()
        val restored = rememberSaveable(saver = Saver<Boolean, Boolean>(save = { true }, restore = { true })) { false }
        val currentTab = books
        SideEffect {
            val page = model.visits.select(path, lang, currentTab, restored)
            Ux.show(page.screen, lang, page.id, page.entry)
        }
        CompositionLocalProvider(LocalDestination provides current.takeIf { word == null }) {
            StudyNavigation(
                reduceMotion = reduceMotion,
                backStack = stack,
                onBack = {
                    // NavDisplay invokes this only for a committed system back, not a preview.
                    (stack.lastOrNull() as? Review)?.let { reviewBack[it]?.invoke() }
                    nav.back()
                },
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
                    libraryEntries(lang, model, nav, ::showWord, reviewBack) {
                        books = true
                        nav.go(Home)
                    }
                    toolsEntries(lang, model, nav, ::showWord, connect)
                },
            )
        }
        word?.let { id ->
            key(id) {
                val owner = rememberViewModelStoreOwner()
                val vm = viewModel(owner) { WordSheetViewModel(lang, data, id) }
                val state = remember(vm) { vm.state(snapshotFlow { picker }) }
                WordSheet(state, id, { picker = true }, { word = null },
                    nav::openChat, writes::toggleMembership, ::create,
                    origin = when (current) {
                        is Chat -> "chat"
                        is Folder -> "folder"
                        Calendar -> "calendar"
                        is Search -> "search"
                        else -> "unknown"
                    })
            }
        }
    }
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) { SnackbarHost(messages) }
}

internal data class PageVisit(val screen: String, val id: String, val entry: String)

// The Activity ViewModel survives rotation, but visit IDs never enter the
// saved navigation state. Restoring a process creates a fresh set of IDs.
internal class ScreenVisits {
    private var active = emptyMap<NavKey, PageVisit>()
    private var language: String? = null

    fun select(path: List<NavKey>, lang: String, books: Boolean, restored: Boolean): PageVisit {
        val languageChanged = language != null && language != lang
        val previous = if (languageChanged) emptyMap() else active
        val keys = path.map { if (it is Chat) Chat(it.id, null) else it }
        val next = keys.associateWith { key ->
            val screen = when (key) {
                Home -> if (books) "books_home" else "practice_home"
                is Browse -> "browse"
                is Chat -> "chat"
                is Folder -> "folder"
                Calendar -> "calendar"
                is Review -> "review"
                is Search -> if (key.books) "book_search" else "practice_search"
                is Preferences -> "settings"
                else -> "unknown"
            }
            val prior = previous[key]
            val entry = when {
                languageChanged -> "language"
                previous.isEmpty() -> if (restored) "restored" else "launch"
                key == Home && prior?.screen != screen -> "tab"
                keys.size < previous.size -> "return"
                else -> "forward"
            }
            PageVisit(screen, prior?.takeIf { it.screen == screen }?.id ?: Ux.id(), entry)
        }
        language = lang
        active = next
        return next.getValue(keys.last())
    }
}

internal val LocalDestination = compositionLocalOf<NavKey?> { null }
internal val LocalPageActive = compositionLocalOf { false }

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
    Surface(surface, color = MaterialTheme.colorScheme.background) {
        CompositionLocalProvider(LocalPageActive provides active(), content = content)
    }
}
