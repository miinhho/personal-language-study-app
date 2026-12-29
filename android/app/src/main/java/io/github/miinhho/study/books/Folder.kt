package io.github.miinhho.study.books

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.SwapVert
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.Locale
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.learnerExample
import io.github.miinhho.study.model.dueCount
import io.github.miinhho.study.model.isManual
import io.github.miinhho.study.ui.BaseForm
import io.github.miinhho.study.ui.TopBar

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun FolderScreen(
    state: StudyState,
    folderId: String?,
    back: () -> Unit,
    word: (String) -> Unit,
    review: (String?) -> Unit,
    toggle: (String, String) -> Unit,
    delete: (String) -> Unit,
    search: () -> Unit,
) {
    var byName by rememberSaveable(folderId) { mutableStateOf(false) }
    var choose by rememberSaveable(folderId) { mutableStateOf(false) }
    var confirm by rememberSaveable(folderId) { mutableStateOf(false) }
    val folder = remember(state.folders, folderId) { state.folders.find { it.id == folderId } }
    if (folderId != null && folder == null) {
        TopBar("단어장", back)
        return
    }
    val words = remember(state.words, state.lang, folder, byName) { state.folderWords(folder, byName) }
    val due = remember(state.words, state.lang, state.now, folder) {
        folder?.let { state.dueCount(it.id) } ?: 0
    }
    Column(Modifier.fillMaxSize()) {
        TopBar(folder?.name ?: "전체 표현", back) {
            IconButton(onClick = search) { Icon(Icons.Default.Search, "검색") }
        }
        LazyColumn(contentPadding = PaddingValues(horizontal = 21.dp, vertical = 10.dp)) {
            item(key = "actions", contentType = "actions") {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    TextButton(onClick = { byName = !byName }, contentPadding = PaddingValues(0.dp)) {
                        Icon(Icons.Default.SwapVert, null, Modifier.size(18.dp))
                        Text(if (byName) "이름순" else "최신순")
                    }
                    if (folder != null) {
                        Spacer(Modifier.weight(1f))
                        ReviewClock(due) { review(folder.id) }
                    }
                }
                if (folder != null) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        AddBookAction("표현 추가") { choose = true }
                        Spacer(Modifier.weight(1f))
                        IconButton(onClick = { confirm = true }) {
                            Icon(Icons.Outlined.Delete, "단어장 삭제", tint = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
            itemsIndexed(words, key = { _, item -> item.id }, contentType = { _, _ -> "word" }) { index, item ->
                if (index > 0) HorizontalDivider()
                WordRow(item) { word(item.id) }
            }
            if (words.isEmpty()) item(key = "empty", contentType = "empty") { EmptyBook("아직 저장한 표현이 없어요.") }
        }
    }
    if (folder == null) return
    if (choose) {
        ModalBottomSheet(
            onDismissRequest = { choose = false },
            sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
            containerColor = MaterialTheme.colorScheme.surface,
        ) {
            Column(Modifier.fillMaxWidth().padding(horizontal = 22.dp)) {
                Text("표현 추가", fontSize = 20.sp, fontWeight = FontWeight.Bold)
                LazyColumn(Modifier.weight(1f, fill = false)) {
                    itemsIndexed(state.words, key = { _, item -> item.id }, contentType = { _, _ -> "selection" }) { index, item ->
                        if (index > 0) HorizontalDivider()
                        WordRow(item, item.id in folder.wordIds) { toggle(folder.id, item.id) }
                    }
                    if (state.words.isEmpty()) item(key = "empty", contentType = "empty") {
                        EmptyBook("대화에서 표현을 먼저 담아 보세요.")
                    }
                }
                FinishSelection { choose = false }
            }
        }
    }
    if (confirm) {
        AlertDialog(
            onDismissRequest = { confirm = false },
            title = { Text("단어장을 삭제할까요?") },
            text = { Text("‘${folder.name}’에 담긴 표현과 복습 기록은 전체 표현에 남아요.") },
            dismissButton = { TextButton(onClick = { confirm = false }) { Text("취소") } },
            confirmButton = {
                TextButton(onClick = {
                    confirm = false
                    delete(folder.id)
                    back()
                }) {
                    Text("삭제", color = MaterialTheme.colorScheme.error)
                }
            },
        )
    }
}

@Composable
internal fun NewFolderDialog(folders: List<Folder>, dismiss: () -> Unit, create: (String) -> Unit) {
    var input by rememberSaveable { mutableStateOf("") }
    val name = input.trim()
    val duplicate = folders.any { it.name == name }
    AlertDialog(
        onDismissRequest = dismiss,
        title = { Text("새 단어장") },
        text = {
            OutlinedTextField(
                value = input,
                onValueChange = { if (it.length <= 30) input = it },
                label = { Text("단어장 이름") },
                isError = duplicate,
                supportingText = { if (duplicate) Text("이미 사용 중인 이름이에요.") },
                singleLine = true,
            )
        },
        dismissButton = { TextButton(onClick = dismiss) { Text("취소") } },
        confirmButton = {
            TextButton(onClick = { create(name) }, enabled = name.isNotEmpty() && !duplicate) {
                Text("만들기")
            }
        },
    )
}

@Composable
private fun AddBookAction(label: String, click: () -> Unit) {
    TextButton(onClick = click, contentPadding = PaddingValues(0.dp)) {
        Icon(Icons.Default.Add, null, Modifier.size(18.dp))
        Text(label)
    }
}

@Composable
private fun FinishSelection(done: () -> Unit) {
    Button(
        onClick = done, shape = RoundedCornerShape(16.dp),
        modifier = Modifier.fillMaxWidth().padding(vertical = 14.dp).heightIn(min = 49.dp),
    ) {
        Text("완료")
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun WordSheet(
    state: StudyState,
    wordId: String,
    picker: Boolean,
    close: () -> Unit,
    open: (String, Int) -> Unit,
    toggle: (String, String) -> Unit,
    create: (String, String?) -> Unit,
) {
    val word = remember(state.words, wordId) { state.words.find { it.id == wordId } } ?: return
    ModalBottomSheet(
        onDismissRequest = close,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = MaterialTheme.colorScheme.surface,
    ) {
        WordContent(state, word, picker, close, open, toggle, create)
    }
}

@Composable
internal fun WordContent(
    state: StudyState,
    word: Word,
    picker: Boolean,
    close: () -> Unit,
    open: (String, Int) -> Unit,
    toggle: (String, String) -> Unit,
    create: (String, String?) -> Unit,
) {
    var picking by rememberSaveable(word.id, picker) { mutableStateOf(picker) }
    var creating by rememberSaveable(word.id) { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().padding(horizontal = 22.dp)) {
        val original = LocalTextStyle.current.copy(localeList = LocaleList(Locale(word.lang)))
        val use = word.original?.usage
        val surface = use?.surface ?: word.lemma
        if (picking) {
            Text("단어장에 추가", fontSize = 20.sp, fontWeight = FontWeight.Bold)
            LazyColumn(Modifier.weight(1f, fill = false)) {
                item(key = "lemma", contentType = "lemma") {
                    Text(
                        surface, Modifier.padding(top = 8.dp), style = original,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    BaseForm(word.lang, use)
                }
                itemsIndexed(
                    state.folders, key = { _, item -> item.id }, contentType = { _, _ -> "folder" },
                ) { index, folder ->
                    if (index > 0) HorizontalDivider()
                    FolderRow(state.lang, folder, index, word.id in folder.wordIds) {
                        toggle(folder.id, word.id)
                    }
                }
                item(key = "create", contentType = "action") { AddBookAction("새 단어장") { creating = true } }
            }
            FinishSelection(close)
        } else {
            val learnerExample = remember(state.lang, state.practices, state.progress, word) {
                state.learnerExample(word, word.sources)
            }
            val practices = remember(state.practices) { state.practices.associateBy { it.id } }
            LazyColumn(Modifier.weight(1f, fill = false)) {
                item(key = "detail", contentType = "detail") {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            surface, Modifier.weight(1f), style = original,
                            fontSize = 22.sp, lineHeight = 30.sp, fontWeight = FontWeight.Bold,
                        )
                        IconButton(onClick = close) { Icon(Icons.Default.Close, "닫기") }
                    }
                    val meaning = use?.meaning ?: word.meaning
                    if (!word.isManual && meaning.isNotBlank()) Text(meaning, fontSize = 17.sp)
                    BaseForm(word.lang, use)
                    Spacer(Modifier.height(16.dp))
                }
                itemsIndexed(
                    word.sources,
                    key = { _, it -> "${it.practiceId}:${it.line}:${it.usage.start}:${it.usage.end}" },
                    contentType = { _, _ -> "example" },
                ) { index, source ->
                    if (index > 0 && !word.isManual) {
                        Text(
                            "${source.usage.surface} · ${source.usage.meaning}", Modifier.padding(bottom = 8.dp),
                            style = original, fontWeight = FontWeight.Medium,
                        )
                    }
                    val line = practices[source.practiceId]?.lines?.getOrNull(source.line)
                    if (line != null) {
                        WordExample(word.lang, line, source.usage)
                        TextButton(
                            onClick = {
                                close()
                                open(source.practiceId, source.line)
                            },
                            contentPadding = PaddingValues(0.dp),
                        ) {
                            Text("원래 대화 보기")
                            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, Modifier.size(16.dp))
                        }
                    }
                }
                if (learnerExample != null) {
                    item(key = "learnerExample", contentType = "action") {
                        TextButton(
                            onClick = {
                                close()
                                open(learnerExample.practiceId, learnerExample.line)
                            },
                            contentPadding = PaddingValues(0.dp),
                        ) {
                            Text("내 대사 보기")
                            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null, Modifier.size(16.dp))
                        }
                    }
                }
            }
            Box(Modifier.align(Alignment.End).padding(bottom = 12.dp)) {
                AddBookAction("단어장에 추가") { picking = true }
            }
        }
    }
    if (creating) {
        NewFolderDialog(state.folders, dismiss = { creating = false }) {
            create(it, word.id)
            creating = false
        }
    }
}

@Composable
fun WordExample(lang: String, line: Line, usage: Usage) {
    val emphasis = SpanStyle(color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Bold)
    val text = buildAnnotatedString {
        append(line.text)
        if (usage.start >= 0 && usage.start < usage.end && usage.end <= line.text.length &&
            line.text.substring(usage.start, usage.end) == usage.surface
        ) {
            addStyle(emphasis, usage.start, usage.end)
        }
    }
    Column(
        Modifier.fillMaxWidth().background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(15.dp))
            .padding(17.dp),
    ) {
        Text(
            text, fontSize = 16.sp, lineHeight = 27.sp,
            style = LocalTextStyle.current.copy(localeList = LocaleList(Locale(lang))),
        )
        Text(
            if (usage.sense.startsWith("manual:")) "문장 뜻 · ${line.translation}" else line.translation,
            Modifier.padding(top = 7.dp),
            fontSize = 13.sp, lineHeight = 20.sp, color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}
