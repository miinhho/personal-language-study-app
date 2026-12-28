package io.github.miinhho.study

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.animation.*
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import androidx.navigation3.runtime.NavKey
import androidx.navigation3.runtime.entryProvider
import androidx.navigation3.runtime.rememberNavBackStack
import androidx.navigation3.ui.NavDisplay
import dagger.hilt.android.AndroidEntryPoint
import io.github.miinhho.study.books.BooksScreen
import io.github.miinhho.study.books.CalendarScreen
import io.github.miinhho.study.books.FolderScreen
import io.github.miinhho.study.books.WordSheet
import io.github.miinhho.study.chat.ChatScreen
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.ThemeMode
import io.github.miinhho.study.practice.BrowseScreen
import io.github.miinhho.study.practice.PracticeScreen
import io.github.miinhho.study.review.ReviewScreen
import io.github.miinhho.study.sync.Sync
import io.github.miinhho.study.ui.HomeFrame
import io.github.miinhho.study.ui.SearchScreen
import io.github.miinhho.study.ui.SettingsScreen
import io.github.miinhho.study.ui.StudyTheme
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@AndroidEntryPoint
class MainActivity : ComponentActivity() {
    private val model: StudyViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Sync.schedule(this)
        enableEdgeToEdge()
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                while (true) {
                    model.tick()
                    delay(30_000)
                }
            }
        }
        setContent { StudyRoot(model) { lifecycleScope.launch { Sync.connect(this@MainActivity) } } }
    }
}

@Composable
internal fun StudyRoot(model: StudyViewModel, connect: () -> Unit) {
    val data by model.state.collectAsStateWithLifecycle()
    val storageUnavailable by model.storageUnavailable.collectAsStateWithLifecycle()
    val state = data
    val dark = when (state?.theme) {
        ThemeMode.LIGHT -> false
        ThemeMode.DARK -> true
        else -> isSystemInDarkTheme()
    }
    val window = LocalActivity.current?.window
    LaunchedEffect(window, dark) {
        if (window != null) {
            WindowCompat.getInsetsController(window, window.decorView).apply {
                isAppearanceLightStatusBars = !dark
                isAppearanceLightNavigationBars = !dark
            }
        }
    }
    StudyTheme(state?.lang ?: "en", dark) {
        Box(Modifier.fillMaxSize().safeDrawingPadding()) {
            when {
                storageUnavailable -> Text(
                    "저장된 학습 기록을 열지 못했어요. 앱이나 데이터를 삭제하지 말고 설치된 버전과 기기 저장 공간을 확인한 뒤 앱을 다시 열어 주세요.",
                    Modifier.align(Alignment.Center).padding(24.dp),
                )
                state == null -> CircularProgressIndicator(Modifier.align(Alignment.Center))
                else -> StudyApp(state, model, connect)
            }
        }
    }
}

@Serializable
private enum class Page { Home, Browse, Chat, Folder, Calendar, Review, Search, Settings }

@Serializable
private data class Route(
    val page: Page,
    val id: String? = null,
    val index: Int? = null,
    val visit: Int = 0,
) : NavKey

@Composable
internal fun StudyApp(state: StudyState, model: StudyViewModel, connect: () -> Unit) {
    var books by rememberSaveable { mutableStateOf(false) }
    var word by rememberSaveable(state.lang) { mutableStateOf<String?>(null) }
    var picker by rememberSaveable(state.lang) { mutableStateOf(false) }
    // A recovered preference can switch languages while a detail screen is open.
    val stack = key(state.lang) { rememberNavBackStack(Route(Page.Home)) }
    val browseState = rememberSaveableStateHolder()
    val messages = remember { SnackbarHostState() }
    LaunchedEffect(model) { model.messages.collect { messages.showSnackbar(it) } }

    fun go(route: Route) {
        val previous = stack.indexOf(route)
        if (previous < 0) stack.add(route)
        else while (stack.lastIndex > previous) stack.removeAt(stack.lastIndex)
    }
    fun back() { if (stack.size > 1) stack.removeAt(stack.lastIndex) }
    fun search() = go(Route(Page.Search))
    fun settings() = go(Route(Page.Settings))
    fun openChat(id: String, line: Int? = null) {
        val previous = stack.lastOrNull { it is Route && it.page == Page.Chat && it.id == id } as? Route
        val sameScreen = previous == stack.last()
        if (sameScreen && line == null) return
        if (previous == null) {
            go(Route(Page.Chat, id, line))
        } else {
            go(previous)
            // A source link is an explicit seek, even when it repeats the original link.
            if (line != null) stack[stack.lastIndex] = previous.copy(index = line, visit = previous.visit + 1)
        }
        if (sameScreen && line != null) model.position(id, line, 0) else model.open(id, line)
    }
    fun showWord(id: String) {
        picker = false
        word = id
    }
    fun review(id: String?) = go(Route(Page.Review, id))
    fun folder(id: String?) = go(Route(Page.Folder, id))
    fun create(name: String, id: String?) = model.createFolder(state.lang, name, id)
    fun configure(transform: Settings.() -> Settings) = model.change(state.lang, transform)

    val duration = if (state.settings.reduceMotion) 0 else 160
    NavDisplay(
        backStack = stack,
        onBack = ::back,
        transitionSpec = { fadeIn(androidx.compose.animation.core.tween(duration)) togetherWith ExitTransition.None },
        popTransitionSpec = { EnterTransition.None togetherWith fadeOut(androidx.compose.animation.core.tween(duration)) },
        entryProvider = entryProvider {
            entry<Route> { route ->
                when (route.page) {
                    Page.Home -> {
                        val holder = rememberSaveableStateHolder()
                        HomeFrame(state.lang, books, model::select, { books = it }, ::search, ::settings) {
                            holder.SaveableStateProvider(state.lang + books) {
                                if (books) {
                                    BooksScreen(state, ::folder, { go(Route(Page.Calendar)) }, ::review, ::create)
                                } else {
                                    PracticeScreen(state, { openChat(it) }, ::settings) { category, filter ->
                                        go(Route(Page.Browse, category, filter))
                                    }
                                }
                            }
                        }
                    }
                    Page.Browse -> {
                        val filter = route.index ?: 0
                        val content = @Composable {
                            BrowseScreen(state, route.id, filter, ::back, { openChat(it) }, model::bookmark, ::search)
                        }
                        // Shortcuts start on the requested tab. NavDisplay retains it during a chat.
                        if (filter == 0) browseState.SaveableStateProvider("${state.lang}:${route.id}", content)
                        else content()
                    }
                    Page.Chat -> {
                        val id = requireNotNull(route.id)
                        ChatScreen(
                            state, id, route.index, ::back, { model.bookmark(id) },
                            { line, offset -> model.position(id, line, offset) },
                            { kind, line, source -> model.log(id, kind, line, source) },
                            model::collect, ::showWord, { picker = true; word = it },
                            { updated -> configure { copy(speed = updated.speed) } }, ::settings,
                        )
                    }
                    Page.Folder -> FolderScreen(
                        state, route.id, ::back, ::showWord, ::review, model::toggleMembership,
                        model::deleteFolder, ::search,
                    )
                    Page.Calendar -> CalendarScreen(state, ::back, ::showWord, ::openChat)
                    Page.Review -> ReviewScreen(
                        state, route.id, ::back,
                        {
                            books = true
                            while (stack.size > 1) back()
                        },
                        ::openChat,
                        model::grade,
                    )
                    Page.Search -> SearchScreen(
                        state, books, ::back, ::openChat, model::bookmark, ::folder, ::showWord,
                    )
                    Page.Settings -> {
                        val status by Sync.status.collectAsStateWithLifecycle()
                        val setupUid by Sync.setupUid.collectAsStateWithLifecycle()
                        SettingsScreen(
                            state, status, ::back, ::configure, model::submitGeneration, connect, setupUid,
                            canConnect = Sync.canConnect, changeTheme = model::selectTheme,
                        )
                    }
                }
            }
        },
    )
    word?.let { id ->
        WordSheet(state, id, picker, { word = null }, ::openChat, model::toggleMembership, ::create)
    }
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) { SnackbarHost(messages) }
}
