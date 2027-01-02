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
import io.github.miinhho.study.ui.StudyTab
import io.github.miinhho.study.grammar.GrammarHome
import io.github.miinhho.study.kanji.KanjiHome
import io.github.miinhho.study.kanji.KanjiProvider
import io.github.miinhho.study.review.ReviewHomeScreen
import io.github.miinhho.study.review.ReviewHomeViewModel

@Composable
internal fun StudyApp(lang: String, reduceMotion: Boolean, model: StudyViewModel, connect: () -> Unit) {
    var english by rememberSaveable { mutableStateOf(StudyTab.PRACTICE) }
    var japanese by rememberSaveable { mutableStateOf(StudyTab.PRACTICE) }
    val tab = if (lang == "ja") japanese else english
    fun switchTab(next: StudyTab) {
        if (lang == "en") english = next
        japanese = next
    }
    fun language(next: String) {
        if (next == lang) return
        // A brief visit to English must not displace a Japanese-only tab.
        if (next == "en" && !tab.japaneseOnly) english = tab
        model.select(next)
    }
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
        var picker by rememberSaveable { mutableStateOf<String?>(null) }
        fun showWord(id: String) = nav.go(WordDetail(id, stack.last() is Review))
        fun pickFolder(id: String) { picker = id }
        fun create(name: String, id: String?) = writes.createFolder(lang, name, id)
        fun search() = nav.go(when (tab) {
            StudyTab.PRACTICE -> Search(false)
            StudyTab.BOOKS -> Search(true)
            StudyTab.KANJI -> SearchKanji
            StudyTab.GRAMMAR -> SearchGrammar
            StudyTab.REVIEW -> SearchReview
        })

        KanjiProvider(model, { nav.go(Glyph(it)) }) {
            StudyNavigation(
                reduceMotion = reduceMotion,
                backStack = stack,
                onBack = nav::back,
                entryProvider = entryProvider {
                    entry<Home> { route ->
                        PageSurface({ nav.active(route) }) {
                            HomeFrame(lang, tab, ::language, ::switchTab, ::search, { nav.go(Preferences()) }) {
                                tabs.SaveableStateProvider("$lang:$tab") {
                                    HomeContent(lang, tab, model, nav, ::showWord, ::create, ::switchTab)
                                }
                            }
                        }
                    }
                    practiceEntries(lang, model, nav, filters, ::showWord, ::pickFolder)
                    learningEntries(lang, model, nav, ::showWord, ::pickFolder)
                    libraryEntries(lang, model, nav, ::showWord, ::pickFolder, ::create) {
                        switchTab(StudyTab.BOOKS)
                        nav.go(Home)
                    }
                    toolsEntries(lang, model, nav, ::showWord, connect)
                },
            )
            picker?.let { id ->
                key(id) {
                    val owner = rememberViewModelStoreOwner()
                    val vm = viewModel(owner) { WordSheetViewModel(lang, data, id) }
                    val state = remember(vm) { vm.state(kotlinx.coroutines.flow.flowOf(true)) }
                    WordSheet(state, id, {}, { picker = null }, nav::openSource, writes::toggleMembership, ::create)
                }
            }
        }
    }
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) { SnackbarHost(messages) }
}

@Composable
private fun HomeContent(
    lang: String,
    tab: StudyTab,
    model: StudyViewModel,
    nav: StudyNavigator,
    showWord: (String) -> Unit,
    create: (String, String?) -> Unit,
    switchTab: (StudyTab) -> Unit,
) {
    val data = model.queries
    when (tab) {
        StudyTab.BOOKS -> {
            val vm = viewModel(key = "books:$lang") { BooksViewModel(lang, data) }
            TabContent(vm.state) {
                BooksScreen(it, { id -> nav.go(Folder(id)) }, { nav.go(Calendar) }, showWord, create)
            }
        }
        StudyTab.PRACTICE -> {
            val vm = viewModel(key = "practice:$lang") { PracticeViewModel(lang, data, studyClock) }
            TabContent(vm.state) { state ->
                PracticeScreen(state, { nav.openChat(it) }, { nav.go(Preferences(sync = true)) },
                    arrange = { nav.go(Arrange(it)) }) { category, filter ->
                    nav.go(Browse(category, filter))
                }
            }
        }
        StudyTab.KANJI -> KanjiHome(model, { nav.go(Glyph(it)) }, { nav.go(GlyphReview(it)) })
        StudyTab.GRAMMAR -> GrammarHome(model) { nav.go(Lesson(it)) }
        StudyTab.REVIEW -> {
            val vm = viewModel(key = "reviewHome:$lang") { ReviewHomeViewModel(lang, data, studyClock) }
            TabContent(vm.state) {
                ReviewHomeScreen(it, { nav.go(Review(null)) }, { nav.go(GlyphReview(null)) },
                    { nav.go(Arrange(it)) }, { switchTab(StudyTab.PRACTICE) })
            }
        }
    }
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
