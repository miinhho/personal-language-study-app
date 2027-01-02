package io.github.miinhho.study

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.lifecycle.compose.LifecycleStartEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.rememberViewModelStoreOwner
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation3.runtime.entryProvider
import androidx.navigation3.runtime.rememberNavBackStack
import io.github.miinhho.study.analytics.rememberLanguageSwitch
import io.github.miinhho.study.books.*
import io.github.miinhho.study.grammar.Contents
import io.github.miinhho.study.grammar.rememberReading
import io.github.miinhho.study.kanji.KanjiHome
import io.github.miinhho.study.kanji.KanjiProvider
import io.github.miinhho.study.kanji.Shelf
import io.github.miinhho.study.kanji.rememberScheduled
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.navigation.*
import io.github.miinhho.study.practice.PracticeScreen
import io.github.miinhho.study.practice.PracticeUiState
import io.github.miinhho.study.practice.PracticeViewModel
import io.github.miinhho.study.textbook.Entry
import io.github.miinhho.study.ui.HomeFrame
import io.github.miinhho.study.ui.StudyTab

@Composable
internal fun StudyApp(
    lang: String,
    reduceMotion: Boolean,
    model: StudyViewModel,
    reduceSwitchMotion: Boolean = reduceMotion,
    connect: () -> Unit,
) {
    var english by rememberSaveable { mutableStateOf(StudyTab.PRACTICE) }
    var japanese by rememberSaveable { mutableStateOf(StudyTab.PRACTICE) }
    val tab = if (lang == "ja") japanese else english
    val timing = rememberLanguageSwitch()
    fun switchTab(next: StudyTab) {
        if (next != tab) timing.cancel()
        if (lang == "en") english = next
        japanese = next
    }
    fun language(next: String) {
        if (next == (model.requestedLanguage ?: lang)) return
        // A brief visit to English must not displace a Japanese-only tab.
        if (next == "en" && !tab.japaneseOnly) english = tab
        timing.start(next, (if (next == "en") english else japanese).name.lowercase())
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

    val stack = rememberNavBackStack(Home)
    val nav = remember(stack, writes) { StudyNavigator(stack, writes) }
    var picker by rememberSaveable(lang) { mutableStateOf<String?>(null) }
    // Preferences may recover while the user is in a fallback-language detail.
    // Never bind that detail (or its restored state) to a different language.
    var stackLanguage by rememberSaveable { mutableStateOf(lang) }
    if (stackLanguage != lang) {
        SideEffect { stackLanguage = lang }
        if (!nav.active(Home)) {
            SideEffect { nav.go(Home) }
            return
        }
    }
    fun showWord(id: String) = nav.openWord(id)
    fun pickFolder(id: String) { picker = id }
    fun create(name: String, id: String?) = writes.createFolder(lang, name, id)
    fun search() = nav.go(when (tab) {
        StudyTab.PRACTICE -> Search(false)
        StudyTab.BOOKS -> Search(true)
        StudyTab.KANJI -> SearchKanji
        StudyTab.GRAMMAR -> SearchGrammar
    })

    KanjiProvider(model, nav::openGlyph) {
        StudyNavigation(
            reduceMotion = reduceMotion,
            backStack = stack,
            onBack = nav::back,
            entryProvider = entryProvider {
                entry<Home> { route ->
                    PageSurface({ nav.active(route) }) {
                        val result = key(lang, tab) { homeResult(lang, tab, model) }
                        if (result != null) SideEffect { timing.ready(lang, result.isSuccess) }
                        HomeFrame(lang, tab, ::language, ::switchTab, ::search, { nav.go(Preferences()) }, reduceSwitchMotion) {
                            HomeBody(lang, tab, result, reduceSwitchMotion) { key, page ->
                                tabs.SaveableStateProvider(key) {
                                    HomeContent(page, nav, ::showWord, ::create, ::switchTab)
                                }
                            }
                        }
                    }
                }
                practiceEntries(lang, model, nav, filters, ::showWord, ::pickFolder)
                learningEntries(lang, model, nav, ::showWord, ::pickFolder)
                libraryEntries(lang, model, nav, ::showWord, ::pickFolder, ::create)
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
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) { SnackbarHost(messages) }
}

private sealed interface HomeData {
    class Books(val state: BooksUiState) : HomeData
    class Practice(val state: PracticeUiState) : HomeData
    class Kanji(val shelf: Shelf, val due: Set<String>) : HomeData
    class Grammar(val settings: Settings, val catalog: List<Entry>) : HomeData
}

@Composable
private fun homeResult(lang: String, tab: StudyTab, model: StudyViewModel): Result<HomeData>? = when (tab) {
    StudyTab.BOOKS -> {
        val vm = viewModel(key = "books:$lang") { BooksViewModel(lang, model.queries, studyClock) }
        vm.state.collectAsStateWithLifecycle().value?.map { HomeData.Books(it) }
    }
    StudyTab.PRACTICE -> {
        val vm = viewModel(key = "practice:$lang") { PracticeViewModel(lang, model.queries, studyClock) }
        vm.state.collectAsStateWithLifecycle().value?.map { HomeData.Practice(it) }
    }
    StudyTab.KANJI -> readState(rememberScheduled(model))?.map { (shelf, due) -> HomeData.Kanji(shelf, due) }
    StudyTab.GRAMMAR -> readState(rememberReading(model))?.map { (settings, catalog) -> HomeData.Grammar(settings, catalog) }
}

@Composable
private fun HomeContent(
    data: HomeData,
    nav: StudyNavigator,
    showWord: (String) -> Unit,
    create: (String, String?) -> Unit,
    switchTab: (StudyTab) -> Unit,
) {
    when (data) {
        is HomeData.Books ->
            BooksScreen(data.state, { id -> nav.go(Folder(id)) }, { nav.go(Calendar) }, showWord, create,
                review = { nav.go(Review(null)) }, practice = { switchTab(StudyTab.PRACTICE) })
        is HomeData.Practice ->
            PracticeScreen(data.state, { nav.openChat(it) }, { nav.go(Preferences(sync = true)) },
                sentenceReview = { nav.go(SentenceSession) }) { category, filter ->
                nav.go(Browse(category, filter))
            }
        is HomeData.Kanji -> KanjiHome(data.shelf, data.due, { nav.go(Glyph(it)) }, { nav.go(GlyphReview(it)) })
        is HomeData.Grammar -> Contents(data.settings, data.catalog) { nav.openLesson(it) }
    }
}

private class HomePage<T : Any>(val lang: String, val tab: StudyTab, val result: Result<T>)

// Keep just the previous rendered model while the new subscription starts.
// Its controls are inert. A read failure ends the transition like any other result.
@Composable
internal fun <T : Any> HomeBody(
    lang: String,
    tab: StudyTab,
    result: Result<T>?,
    reduceMotion: Boolean,
    content: @Composable (String, T) -> Unit,
) {
    var last by remember { mutableStateOf<HomePage<T>?>(null) }
    val page = if (result != null) {
        val ready = HomePage(lang, tab, result)
        SideEffect { last = ready }
        ready
    } else last
    val pending = result == null && page != null
    val opacity by animateFloatAsState(
        if (pending && !reduceMotion) .72f else 1f,
        tween(if (reduceMotion) 0 else 140),
        label = "Home content",
    )
    val inactive = if (pending) Modifier.clearAndSetSemantics { }.onPreviewKeyEvent { true } else Modifier
    Box(Modifier.fillMaxSize().then(inactive).acceptInputWhen { !pending }.graphicsLayer { alpha = opacity }) {
        DisplayResult(page?.result) { state ->
            checkNotNull(page)
            content("${page.lang}:${page.tab}", state)
        }
        if (pending) Waiting()
    }
}

// The outgoing surface remains partly visible during a slide.
@Composable
internal fun PageSurface(active: () -> Boolean, content: @Composable () -> Unit) {
    Surface(Modifier.fillMaxSize().acceptInputWhen(active), color = MaterialTheme.colorScheme.background, content = content)
}

@Composable
private fun Modifier.acceptInputWhen(active: () -> Boolean): Modifier {
    val isActive by rememberUpdatedState(active)
    return pointerInput(Unit) {
        awaitPointerEventScope {
            while (true) {
                val event = awaitPointerEvent(PointerEventPass.Initial)
                if (!isActive()) event.changes.forEach { it.consume() }
            }
        }
    }
}
