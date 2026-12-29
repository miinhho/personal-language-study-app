package io.github.miinhho.study.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.books.BookSearch
import io.github.miinhho.study.model.GenerationSettings
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.ThemeMode
import io.github.miinhho.study.practice.PracticeSearch

private const val generationTiming = "내일부터 PC가 동기화 후 처음 세우는 계획에 반영돼요."

private enum class SettingsSection { Theme, Generation, Language, Sync, Sources }

@Composable
fun SettingsScreen(
    state: StudyState,
    status: String,
    back: () -> Unit,
    change: (Settings.() -> Settings) -> Unit,
    submitGeneration: (String, GenerationSettings) -> Unit,
    connect: () -> Unit,
    setupUid: String? = null,
    canConnect: Boolean = true,
    changeTheme: (ThemeMode) -> Unit = {},
    openSync: Boolean = false,
) {
    val start = if (openSync) SettingsSection.Sync else SettingsSection.Theme
    val scroll = rememberLazyListState(initialFirstVisibleItemIndex = start.ordinal)
    Column(Modifier.fillMaxSize()) {
        TopBar("학습 설정", back)
        LazyColumn(state = scroll, contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 24.dp)) {
            items(SettingsSection.entries, key = { it.name }) { section ->
                when (section) {
                    SettingsSection.Theme -> ThemePicker(state.theme, changeTheme)
                    SettingsSection.Generation -> GenerationOptions(state, submitGeneration)
                    SettingsSection.Language -> LanguageOptions(state.lang, state.settings, change)
                    SettingsSection.Sync -> SyncOptions(status, setupUid, canConnect, connect)
                    SettingsSection.Sources -> DictionarySources()
                }
            }
        }
    }
}

@Composable
private fun ThemePicker(theme: ThemeMode, changeTheme: (ThemeMode) -> Unit) {
    Section("앱 테마")
    SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
        ThemeMode.entries.forEachIndexed { index, mode ->
            SegmentedButton(
                selected = theme == mode,
                onClick = { changeTheme(mode) },
                shape = SegmentedButtonDefaults.itemShape(index, ThemeMode.entries.size),
                icon = {},
                colors = SegmentedButtonDefaults.colors(
                    activeContainerColor = MaterialTheme.colorScheme.primary,
                    activeContentColor = MaterialTheme.colorScheme.onPrimary,
                ),
            ) {
                Text(when (mode) {
                    ThemeMode.SYSTEM -> "시스템"
                    ThemeMode.LIGHT -> "라이트"
                    ThemeMode.DARK -> "다크"
                })
            }
        }
    }
}

@Composable
private fun GenerationOptions(state: StudyState, submit: (String, GenerationSettings) -> Unit) {
    Section("새 실습")
    Text(
        "새 실습이 한도에 가까우면 하루 목표보다 적게 만들어요. $generationTiming",
        style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
    GenerationOption("영어", state.generation("en"), state.unreadCount("en")) { submit("en", it) }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    GenerationOption("일본어", state.generation("ja"), state.unreadCount("ja")) { submit("ja", it) }
}

@Composable
private fun LanguageOptions(lang: String, config: Settings, change: (Settings.() -> Settings) -> Unit) {
    val language = if (lang == "ja") "일본어" else "영어"
    Section("$language 대화 표시")
    Option("한국어 번역", config.translation) { change { copy(translation = it) } }
    if (lang == "ja") {
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        Option("후리가나", config.furigana) { change { copy(furigana = it) } }
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    Option("내 대사 가리기", config.mask) { change { copy(mask = it) } }
    Section("$language 음성 및 화면")
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClickLabel = "재생 속도 변경") {
            change { copy(speed = nextSpeed()) }
        }.heightIn(min = 56.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("재생 속도", Modifier.weight(1f))
        Text("${config.speed}×", color = MaterialTheme.colorScheme.primary)
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    Option("동작 줄이기", config.reduceMotion) { change { copy(reduceMotion = it) } }
}

@Composable
private fun SyncOptions(status: String, setupUid: String?, canConnect: Boolean, connect: () -> Unit) {
    Section("자료와 학습 기록")
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(
            status.replace(" · ", "\n"), Modifier.weight(1f), fontSize = 13.sp, lineHeight = 20.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        TextButton(connect, enabled = canConnect) { Text("동기화") }
    }
    if (setupUid != null) {
        Text("동기화하려면 아래 UID를 소유자로 등록하세요.", fontSize = 14.sp)
        SelectionContainer {
            Text(setupUid, Modifier.padding(vertical = 8.dp), color = MaterialTheme.colorScheme.primary)
        }
    }
}

@Composable
private fun DictionarySources() {
    Section("어휘 자료 출처")
    Text("사전의 뜻을 바탕으로 문맥에 맞게 풀이했어요.", style = MaterialTheme.typography.bodyMedium)
    SourceLink("Open English WordNet Community", "https://en-word.net/")
    SourceLink("CC BY 4.0", "https://creativecommons.org/licenses/by/4.0/")
    SourceLink("JMdict", "https://www.edrdg.org/jmdict/j_jmdict.html")
    Text("© James William Breen & Electronic Dictionary Research and Development Group", fontSize = 13.sp)
    SourceLink("EDRDG 이용 조건 · CC BY-SA 4.0", "https://www.edrdg.org/edrdg/licence.html")
}

@Composable
private fun SourceLink(label: String, url: String) {
    val links = LocalUriHandler.current
    var unavailable by rememberSaveable(url) { mutableStateOf(false) }
    TextButton(onClick = {
        unavailable = try {
            links.openUri(url)
            false
        } catch (_: IllegalArgumentException) {
            true
        }
    }) { Text(label) }
    if (unavailable) {
        Text("링크를 열 수 없어요. 아래 주소를 복사해 주세요.", style = MaterialTheme.typography.bodyMedium)
        SelectionContainer { Text(url, style = MaterialTheme.typography.bodyMedium) }
    }
}

@Composable
private fun GenerationOption(name: String, config: GenerationSettings, unread: Int, save: (GenerationSettings) -> Unit) {
    var editing by rememberSaveable { mutableStateOf(false) }
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClickLabel = "수정") { editing = true }
            .padding(vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            val daily = if (config.daily == 0) "생성 일시정지" else "하루 목표 ${config.daily}편"
            Text("$name · $daily", fontWeight = FontWeight.Medium)
            Text(
                "이 기기의 새 실습 ${unread}편 · 한도 ${config.unreadLimit}편",
                style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Icon(Icons.Outlined.Edit, "$name 새 실습 설정", tint = MaterialTheme.colorScheme.primary)
    }
    if (editing) {
        var daily by rememberSaveable { mutableStateOf(config.daily.toString()) }
        var limit by rememberSaveable { mutableStateOf(config.unreadLimit.toString()) }
        val count = daily.toIntOrNull()?.takeIf { it in 0..10 }
        val cap = limit.toIntOrNull()?.takeIf { it in 1..100 }
        val unchanged = count == config.daily && cap == config.unreadLimit
        AlertDialog(
            onDismissRequest = { editing = false },
            title = { Text("$name 새 실습") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    OutlinedTextField(
                        value = daily, onValueChange = { daily = it },
                        label = { Text("하루 생성 목표") }, singleLine = true,
                        supportingText = { Text("0~10편 · 0이면 생성 일시정지") },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Next),
                        isError = count == null,
                    )
                    OutlinedTextField(
                        value = limit, onValueChange = { limit = it },
                        label = { Text("새 실습 한도") }, singleLine = true,
                        supportingText = { Text("1~100편") },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
                        isError = cap == null,
                    )
                    if (unchanged) Text("PC 복원이나 앱 재설치 후에는 이 기기의 설정을 다시 보낼 수 있어요.")
                    Text(generationTiming)
                }
            },
            dismissButton = { TextButton({ editing = false }) { Text("취소") } },
            confirmButton = {
                TextButton(
                    enabled = count != null && cap != null,
                    onClick = {
                        if (count == null || cap == null) return@TextButton
                        save(config.copy(daily = count, unreadLimit = cap))
                        editing = false
                    },
                ) { Text(if (unchanged) "다시 보내기" else "저장") }
            },
        )
    }
}

@Composable
private fun Section(title: String) {
    Text(
        title, Modifier.padding(top = 24.dp, bottom = 4.dp).semantics { heading() },
        color = MaterialTheme.colorScheme.primary, fontSize = 14.sp, fontWeight = FontWeight.Bold,
    )
}

@Composable
private fun Option(label: String, checked: Boolean, change: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().toggleable(checked, role = Role.Switch, onValueChange = change).heightIn(min = 56.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, Modifier.weight(1f))
        Switch(checked, onCheckedChange = null)
    }
}

@Composable
fun SearchScreen(
    state: StudyState,
    books: Boolean,
    back: () -> Unit,
    open: (String, Int?) -> Unit,
    bookmark: (String) -> Unit,
    folder: (String?) -> Unit,
    word: (String) -> Unit,
) {
    var query by rememberSaveable(state.lang, books) { mutableStateOf("") }
    Column(Modifier.fillMaxSize()) {
        TopBar("검색", back)
        SearchField(query, books) { query = it }
        if (books) BookSearch(state, query, folder, word) else PracticeSearch(state, query, open, bookmark)
    }
}

@Composable
private fun SearchField(query: String, books: Boolean, change: (String) -> Unit) {
    val focus = LocalFocusManager.current
    val colors = MaterialTheme.colorScheme
    OutlinedTextField(
        value = query, onValueChange = change,
        modifier = Modifier.fillMaxWidth().padding(horizontal = 21.dp, vertical = 10.dp),
        singleLine = true, shape = MaterialTheme.shapes.large,
        leadingIcon = { Icon(Icons.Outlined.Search, null) },
        trailingIcon = if (query.isEmpty()) null else {
            { IconButton({ change("") }) { Icon(Icons.Outlined.Close, "검색어 지우기") } }
        },
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        keyboardActions = KeyboardActions(onSearch = { focus.clearFocus() }),
        colors = OutlinedTextFieldDefaults.colors(
            unfocusedContainerColor = colors.surfaceContainer,
            unfocusedBorderColor = colors.surfaceContainer,
            focusedContainerColor = colors.surfaceContainerLowest,
        ),
        placeholder = { Text(if (books) "표현, 예문, 단어장" else "제목, 원문, 번역, 표현") },
    )
}
