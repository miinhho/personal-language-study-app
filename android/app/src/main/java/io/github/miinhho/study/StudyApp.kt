package io.github.miinhho.study

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import androidx.navigation3.runtime.NavKey
import androidx.navigation3.runtime.entryProvider
import androidx.navigation3.runtime.rememberNavBackStack
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import io.github.miinhho.study.books.BooksScreen
import io.github.miinhho.study.books.CalendarScreen
import io.github.miinhho.study.books.FolderScreen
import io.github.miinhho.study.books.WordSheet
import io.github.miinhho.study.chat.ChatScreen
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.practice.BrowseScreen
import io.github.miinhho.study.practice.PracticeScreen
import io.github.miinhho.study.review.ReviewScreen
import io.github.miinhho.study.sync.Sync
import io.github.miinhho.study.ui.HomeFrame
import io.github.miinhho.study.ui.SearchScreen
import io.github.miinhho.study.ui.SettingsScreen
import java.time.ZonedDateTime
import kotlinx.coroutines.delay
import kotlinx.serialization.Serializable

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
internal fun StudyApp(data: State<StudyState?>, model: StudyViewModel, connect: () -> Unit) {
    val lang by remember(data) { derivedStateOf { requireNotNull(data.value).lang } }
    val reduceMotion by remember(data) { derivedStateOf { requireNotNull(data.value).settings.reduceMotion } }
    var books by rememberSaveable { mutableStateOf(false) }
    var word by rememberSaveable(lang) { mutableStateOf<String?>(null) }
    var picker by rememberSaveable(lang) { mutableStateOf(false) }
    // A recovered preference can switch languages while a detail screen is open.
    val stack = key(lang) { rememberNavBackStack(Route(Page.Home)) }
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
    fun create(name: String, id: String?) = model.createFolder(lang, name, id)
    fun configure(transform: Settings.() -> Settings) = model.change(lang, transform)

    val holder = rememberSaveableStateHolder()
    key(lang) {
        StudyNavigation(
            reduceMotion = reduceMotion,
            backStack = stack,
            onBack = ::back,
            entryProvider = entryProvider {
                entry<Route> { route ->
                    fun leave() {
                        if (stack.lastOrNull() == route) back()
                    }
                    val bookTab = (route.page == Page.Home || route.page == Page.Search) && books
                    val state = pageState(data, route.page, bookTab)
                    PageSurface(active = { stack.lastOrNull() == route }) {
                        when (route.page) {
                            Page.Home -> {
                                HomeFrame(lang, books, model::select, { books = it }, ::search, ::settings) {
                                    holder.SaveableStateProvider(lang + books) {
                                        if (books) {
                                            BooksScreen(state, ::folder, { go(Route(Page.Calendar)) }, ::review, ::create)
                                        } else {
                                            PracticeScreen(state, { openChat(it) }, { go(Route(Page.Settings, "sync")) }) { category, filter ->
                                                go(Route(Page.Browse, category, filter))
                                            }
                                        }
                                    }
                                }
                            }
                            Page.Browse -> {
                                val filter = route.index ?: 0
                                val content = @Composable {
                                    BrowseScreen(state, route.id, filter, ::leave, { openChat(it) }, model::bookmark, ::search)
                                }
                                // Shortcuts start on the requested tab. NavDisplay retains it during a chat.
                                if (filter == 0) browseState.SaveableStateProvider("${lang}:${route.id}", content)
                                else content()
                            }
                            Page.Chat -> {
                                val id = requireNotNull(route.id)
                                ChatScreen(
                                    state, id, route.index, ::leave, { model.bookmark(id) },
                                    { line, offset -> model.position(id, line, offset) },
                                    { kind, line, source -> model.log(id, kind, line, source) },
                                    model::collect, ::showWord, { picker = true; word = it },
                                    { updated -> configure { copy(speed = updated.speed) } }, ::settings,
                                )
                            }
                            Page.Folder -> FolderScreen(
                                state, route.id, ::leave, ::showWord, ::review, model::toggleMembership,
                                model::deleteFolder, ::search,
                            )
                            Page.Calendar -> CalendarScreen(state, ::leave, ::showWord, ::openChat)
                            Page.Review -> ReviewScreen(
                                state, route.id, ::leave,
                                {
                                    books = true
                                    while (stack.size > 1) back()
                                },
                                ::openChat,
                                model::grade,
                            )
                            Page.Search -> SearchScreen(
                                state, books, ::leave, ::openChat, model::bookmark, ::folder, ::showWord,
                            )
                            Page.Settings -> {
                                val status by Sync.status.collectAsStateWithLifecycle()
                                val setupUid by Sync.setupUid.collectAsStateWithLifecycle()
                                SettingsScreen(
                                    state, status, ::leave, ::configure, model::submitGeneration, connect, setupUid,
                                    canConnect = Sync.canConnect, changeTheme = model::selectTheme,
                                    openSync = route.id == "sync",
                                )
                            }
                        }
                    }
                }
            },
        )
    }
    word?.let { id ->
        WordSheet(requireNotNull(data.value), id, picker, { word = null }, ::openChat, model::toggleMembership, ::create)
    }
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) { SnackbarHost(messages) }
}

@Composable
private fun pageState(data: State<StudyState?>, page: Page, books: Boolean): StudyState {
    val snapshot by remember(data, page, books) {
        derivedStateOf(structuralEqualityPolicy()) {
            val source = requireNotNull(data.value)
            with(source) {
                val base = StudyState(lang = lang, now = 0L)
                when (page) {
                    Page.Settings -> base.copy(
                        settings = settings, theme = theme, generationSettings = generationSettings,
                        unreadCounts = unreadCounts,
                    )
                    Page.Chat -> base.copy(practices = practices, progress = progress, words = words, settings = settings)
                    Page.Search -> if (books) base.copy(words = words, folders = folders, practices = practices)
                        else base.copy(practices = practices, progress = progress)
                    Page.Browse -> base.copy(practices = practices, progress = progress, events = events)
                    Page.Home -> if (books) base.copy(words = words, folders = folders)
                        else base.copy(practices = practices, progress = progress)
                    Page.Calendar -> base.copy(words = words, practices = practices, events = events)
                    Page.Folder -> base.copy(words = words, folders = folders)
                    Page.Review -> base.copy(
                        words = words, folders = folders, practices = practices, progress = progress, settings = settings,
                    )
                }
            }
        }
    }
    if (page == Page.Settings || page == Page.Search || page == Page.Chat) return snapshot
    val lifecycle = androidx.lifecycle.compose.LocalLifecycleOwner.current.lifecycle
    val dateOnly = page == Page.Calendar || page == Page.Browse || (page == Page.Home && !books)
    fun timestamp(): Long {
        if (!dateOnly) return System.currentTimeMillis()
        val now = ZonedDateTime.now()
        return now.toLocalDate().atStartOfDay(now.zone).toInstant().toEpochMilli()
    }
    val initial = remember(dateOnly) { timestamp() }
    val time by produceState(initial, lifecycle, dateOnly) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            while (true) {
                value = timestamp()
                delay(30_000)
            }
        }
    }
    return remember(snapshot, time) {
        snapshot.copy(now = if (dateOnly) time else System.currentTimeMillis())
    }
}


@Composable
private fun PageSurface(active: () -> Boolean, content: @Composable () -> Unit) {
    // The uncovered part of the outgoing entry can still receive touches while sliding.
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
