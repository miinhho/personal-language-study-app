package io.github.miinhho.study.ui

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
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
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.books.BookSearch
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.practice.PracticeSearch

@Composable
fun SettingsScreen(
    lang: String,
    config: Settings,
    status: String,
    back: () -> Unit,
    change: (Settings.() -> Settings) -> Unit,
    connect: () -> Unit,
    setupUid: String? = null,
) {
    Column(Modifier.fillMaxSize()) {
        TopBar("학습 설정", back)
        Column(Modifier.verticalScroll(rememberScrollState()).padding(horizontal = 21.dp)) {
            Section("대화 표시")
            Option("한국어 번역", config.translation) { change { copy(translation = it) } }
            if (lang == "ja") {
                Option("후리가나", config.furigana) { change { copy(furigana = it) } }
            }
            Option("내 대사 가리기", config.mask) { change { copy(mask = it) } }
            Section("음성")
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("재생 속도", Modifier.weight(1f))
                TextButton({ change { copy(speed = nextSpeed()) } }) { Text("${config.speed}×") }
            }
            Section("화면")
            Option("동작 줄이기", config.reduceMotion) { change { copy(reduceMotion = it) } }
            Section("자료와 학습 기록")
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    status.replace(" · ", "\n"), Modifier.weight(1f), fontSize = 13.sp, lineHeight = 20.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                TextButton(connect) { Text("동기화") }
            }
            if (setupUid != null) {
                Text("동기화하려면 아래 UID를 소유자로 등록하세요.", fontSize = 14.sp)
                SelectionContainer {
                    Text(setupUid, Modifier.padding(vertical = 8.dp), color = MaterialTheme.colorScheme.primary)
                }
            }
            Section("어휘 자료 출처")
            val links = LocalUriHandler.current
            Text("사전의 뜻을 바탕으로 문맥에 맞게 풀이했어요.", style = MaterialTheme.typography.bodyMedium)
            TextButton({ links.openUri("https://en-word.net/") }) { Text("Open English Wordnet Community") }
            TextButton({ links.openUri("https://creativecommons.org/licenses/by/4.0/") }) { Text("CC BY 4.0") }
            TextButton({ links.openUri("https://www.edrdg.org/jmdict/j_jmdict.html") }) { Text("JMdict") }
            Text("© James William Breen & Electronic Dictionary Research and Development Group", fontSize = 13.sp)
            TextButton({ links.openUri("https://www.edrdg.org/edrdg/licence.html") }) {
                Text("EDRDG 이용 조건 · CC BY-SA 4.0")
            }
        }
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
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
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
    var query by rememberSaveable { mutableStateOf("") }
    val focus = LocalFocusManager.current
    val colors = MaterialTheme.colorScheme
    Column(Modifier.fillMaxSize()) {
        TopBar("검색", back)
        OutlinedTextField(
            value = query, onValueChange = { query = it },
            modifier = Modifier.fillMaxWidth().padding(horizontal = 21.dp, vertical = 10.dp),
            singleLine = true, shape = MaterialTheme.shapes.large,
            leadingIcon = { Icon(Icons.Outlined.Search, null) },
            trailingIcon = if (query.isEmpty()) null else {
                { IconButton({ query = "" }) { Icon(Icons.Outlined.Close, "검색어 지우기") } }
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
        if (books) BookSearch(state, query, folder, word) else PracticeSearch(state, query, open, bookmark)
    }
}
