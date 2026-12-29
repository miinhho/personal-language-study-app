package io.github.miinhho.study.chat

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.automirrored.outlined.PlaylistAdd
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.BookmarkBorder
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.RepeatOne
import androidx.compose.material.icons.filled.Settings as SettingsIcon
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SkipPrevious
import androidx.compose.material3.Button
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.State
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.ui.BaseForm
import io.github.miinhho.study.ui.TopBar

@Composable
internal fun ChatContent(
    practice: Practice,
    settings: Settings,
    bookmarked: Boolean,
    playback: State<Playback>,
    selected: Source? = null,
    collectionAction: CollectionAction = CollectionAction.Save,
    saving: Boolean = false,
    snackbar: SnackbarHostState = remember { SnackbarHostState() },
    action: (ChatAction) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    // Only the progress indicator needs the UTF-16 offsets emitted during a sentence.
    val current by remember(playback) {
        derivedStateOf { playback.value.run { PlayingLine(line, playing, repeating) } }
    }
    Column(Modifier.fillMaxSize().background(colors.background)) {
        TopBar(practice.title, { action(ChatAction.Back) }) {
            IconButton({ action(ChatAction.Settings) }) { Icon(Icons.Default.SettingsIcon, "학습 설정") }
        }
        BoxWithConstraints(Modifier.weight(1f)) {
            val sheetLimit = maxHeight * 0.78f
            Column {
                // A collection confirmation must not intercept taps on the next line.
                Column(Modifier.weight(1f)) {
                    DialogueList(practice, settings, current, selected, Modifier.weight(1f), action)
                    SnackbarHost(snackbar, Modifier.align(Alignment.CenterHorizontally))
                }
                if (selected == null) {
                    Controls(practice, settings.speed, current, playback, bookmarked, action)
                } else {
                    ExpressionSheet(
                        practice.lang, selected.usage,
                        remember(practice, selected) { practice.alternatives(selected) },
                        collectionAction, saving, Modifier.heightIn(max = sheetLimit), action,
                    )
                }
            }
        }
    }
}

private data class PlayingLine(val line: Int, val playing: Boolean, val repeating: Boolean)

@Composable
private fun DialogueList(
    practice: Practice,
    settings: Settings,
    playback: PlayingLine,
    selected: Source?,
    modifier: Modifier,
    action: (ChatAction) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    val list = rememberLazyListState()
    val focus = selected?.line ?: playback.line
    LaunchedEffect(focus, selected != null, playback.playing) {
        withFrameNanos { }
        if (list.isScrollInProgress) return@LaunchedEffect
        val info = list.layoutInfo
        val target = focus + 1 // first item is the situation
        val row = info.visibleItemsInfo.find { it.index == target }
        if (row == null || row.offset < info.viewportStartOffset ||
            row.offset + row.size > info.viewportEndOffset
        ) {
            val inset = -(info.viewportEndOffset / 8)
            if (settings.reduceMotion) list.scrollToItem(target, inset)
            else list.animateScrollToItem(target, inset)
        }
    }
    LazyColumn(
        state = list,
        modifier = modifier.fillMaxWidth(),
        contentPadding = PaddingValues(horizontal = 17.dp, vertical = 16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "situation", contentType = "situation") {
            Text(
                practice.situation,
                Modifier.fillMaxWidth().padding(bottom = 13.dp),
                color = colors.onSurfaceVariant,
                fontSize = 12.sp,
                lineHeight = 20.sp,
                textAlign = TextAlign.Center,
            )
        }
        itemsIndexed(
            practice.lines,
            // Line numbers are immutable within a practice in the transfer contract.
            key = { index, _ -> "${practice.id}:$index" },
            contentType = { _, line -> if (line.mine) "mine" else "partner" },
        ) { index, line ->
            val active = playback.line == index
            Bubble(
                practice, index, line, settings,
                active = active,
                speaking = active && playback.playing,
                looping = active && playback.repeating,
                selected = selected?.takeIf { it.line == index }?.usage,
                action = action,
            )
        }
    }
}

@Composable
private fun Bubble(
    practice: Practice,
    index: Int,
    line: Line,
    settings: Settings,
    active: Boolean,
    speaking: Boolean,
    looping: Boolean,
    selected: Usage?,
    action: (ChatAction) -> Unit,
) {
    val mine = line.mine
    val colors = MaterialTheme.colorScheme
    val shape = RoundedCornerShape(if (mine) 19.dp else 5.dp, if (mine) 5.dp else 19.dp, 19.dp, 19.dp)
    var revealed by rememberSaveable(settings.mask) { mutableStateOf(false) }
    val hidden = mine && settings.mask && !revealed
    Row(
        Modifier.fillMaxWidth(),
        horizontalArrangement = if (mine) Arrangement.End else Arrangement.Start,
    ) {
        if (!mine) {
            Avatar()
            Spacer(Modifier.width(9.dp))
        }
        Column(
            Modifier.fillMaxWidth(if (mine) .86f else .97f),
            horizontalAlignment = if (mine) Alignment.End else Alignment.Start,
        ) {
            if (!mine) {
                Text("상대방", Modifier.padding(start = 4.dp, bottom = 6.dp), colors.onSurfaceVariant, fontSize = 11.sp)
            }
            Column(
                Modifier
                    .width(IntrinsicSize.Max)
                    .then(if (speaking) Modifier.border(1.dp, colors.primary.copy(alpha = .6f), shape) else Modifier)
                    .background(if (mine) colors.primaryContainer else colors.surfaceVariant, shape)
                    .padding(horizontal = 15.dp, vertical = 13.dp),
            ) {
                if (hidden) {
                    TextButton({ revealed = true }) { Text("•••　대사 보기") }
                } else {
                    OriginalText(practice, index, selected, settings.furigana) { action(ChatAction.Select(it)) }
                    if (settings.translation) {
                        Text(
                            line.translation, Modifier.padding(top = 5.dp),
                            color = if (mine) colors.onPrimaryContainer else colors.onSurfaceVariant,
                            fontSize = 13.sp, lineHeight = 21.sp,
                        )
                    }
                }
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                IconButton({
                    action(if (speaking) ChatAction.Toggle else ChatAction.Seek(index, play = true))
                }) {
                    if (speaking) Wave()
                    else Icon(
                        Icons.AutoMirrored.Filled.VolumeUp, "문장 재생", Modifier.size(18.dp),
                        tint = if (active) colors.primary else colors.onSurfaceVariant,
                    )
                }
                IconButton({ action(ChatAction.Loop(index)) }) {
                    Icon(
                        Icons.Default.RepeatOne,
                        if (looping) "반복 해제" else "한 문장 반복",
                        Modifier.size(32.dp).background(
                            if (looping) colors.primaryContainer else Color.Transparent, CircleShape,
                        ).padding(6.dp),
                        tint = if (looping) colors.primary else colors.onSurfaceVariant,
                    )
                }
                if (!hidden) {
                    IconButton({ action(ChatAction.Select(practice.wholeLine(index))) }) {
                        Icon(
                            Icons.AutoMirrored.Outlined.PlaylistAdd, "문장 전체 담기", Modifier.size(21.dp),
                            tint = colors.onSurfaceVariant,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun Wave() {
    val tint = MaterialTheme.colorScheme.primary
    Canvas(Modifier.size(22.dp).semantics { contentDescription = "문장 일시정지" }) {
        listOf(7, 13, 16, 10, 6).forEachIndexed { i, h ->
            val x = (i * 5 + 1).dp.toPx()
            val dy = h.dp.toPx() / 2
            drawLine(tint, Offset(x, center.y - dy), Offset(x, center.y + dy), 2.dp.toPx(), StrokeCap.Round)
        }
    }
}

@Composable
private fun Avatar() {
    Canvas(Modifier.size(31.dp)) {
        scale(size.width / 36f, pivot = Offset.Zero) {
            drawCircle(Color(0xFFEFD5B7), 18f, Offset(18f, 18f))
            drawArc(Color(0xFF68868D), 0f, 180f, true, Offset(5f, 11f), androidx.compose.ui.geometry.Size(26f, 24f))
            drawCircle(Color(0xFF52453F), 12f, Offset(18f, 14f))
            drawCircle(Color(0xFFFCE2C8), 10f, Offset(18f, 16f))
            drawPath(
                Path().apply {
                    moveTo(7f, 16f)
                    quadraticTo(7f, 2f, 19f, 3f)
                    quadraticTo(30f, 3f, 29f, 17f)
                    lineTo(20f, 9f)
                    quadraticTo(15f, 15f, 7f, 16f)
                },
                Color(0xFF52453F),
            )
            for (x in listOf(14f, 22f)) drawCircle(Color(0xFF493B37), 1f, Offset(x, 17f))
            drawPath(
                Path().apply {
                    moveTo(15f, 21f)
                    quadraticTo(18f, 24f, 21f, 21f)
                },
                Color(0xFFA06C5C),
                style = Stroke(1f),
            )
        }
    }
}

@Composable
private fun PlaybackProgress(practice: Practice, position: State<Playback>) {
    val colors = MaterialTheme.colorScheme
    val count = practice.lines.size
    fun fraction(playback: Playback) =
        (playback.offset.toFloat() / practice.lines[playback.line].text.length).coerceIn(0f, 1f)
    Canvas(
        Modifier.fillMaxWidth().height(5.dp).semantics {
            val playback = position.value
            contentDescription = "전체 ${count}문장 중 ${playback.line + 1}번째 문장"
            progressBarRangeInfo = ProgressBarRangeInfo((playback.line + fraction(playback)) / count, 0f..1f)
        },
    ) {
        val playback = position.value
        val gap = minOf(4.dp.toPx(), size.width / count / 4)
        val segment = (size.width + gap) / count
        val width = segment - gap
        val stroke = minOf(size.height, width)
        repeat(count) { index ->
            val start = index * segment + stroke / 2
            fun bar(color: Color, fill: Float) {
                drawLine(color, Offset(start, center.y), Offset(start + (width - stroke) * fill, center.y), stroke, StrokeCap.Round)
            }
            when {
                index < playback.line -> bar(colors.primary, 1f)
                index == playback.line -> {
                    bar(colors.secondaryContainer, 1f)
                    bar(colors.primary, fraction(playback))
                }
                else -> bar(colors.outlineVariant, 1f)
            }
        }
    }
}

@Composable
private fun Controls(
    practice: Practice,
    speed: Float,
    playback: PlayingLine,
    position: State<Playback>,
    bookmarked: Boolean,
    action: (ChatAction) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    HorizontalDivider(color = colors.outlineVariant)
    Column(Modifier.padding(start = 20.dp, end = 20.dp, top = 14.dp, bottom = 8.dp)) {
        PlaybackProgress(practice, position)
        Row(
            Modifier.fillMaxWidth().padding(top = 12.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton({ action(ChatAction.Speed) }) {
                Text(
                    "${speed}×",
                    Modifier.clearAndSetSemantics { contentDescription = "재생 속도 ${speed}배" },
                    color = colors.primary, fontSize = 13.sp, fontWeight = FontWeight.Bold,
                )
            }
            IconButton({ action(ChatAction.Seek(playback.line - 1)) }, enabled = playback.line > 0) {
                Icon(Icons.Default.SkipPrevious, "이전 문장")
            }
            FilledIconButton({ action(ChatAction.Toggle) }, Modifier.size(54.dp), shape = CircleShape) {
                if (playback.playing) Icon(Icons.Default.Pause, "일시정지")
                else Icon(Icons.Default.PlayArrow, "재생")
            }
            IconButton(
                { action(ChatAction.Seek(playback.line + 1)) },
                enabled = playback.line < practice.lines.lastIndex,
            ) { Icon(Icons.Default.SkipNext, "다음 문장") }
            IconButton({ action(ChatAction.Bookmark) }) {
                if (bookmarked) Icon(Icons.Default.Check, "실습 저장 해제", tint = colors.primary)
                else Icon(Icons.Default.BookmarkBorder, "실습 저장")
            }
        }
    }
}

@Composable
private fun ExpressionSheet(
    lang: String,
    use: Usage,
    alternatives: List<Source>,
    collectionAction: CollectionAction,
    saving: Boolean,
    modifier: Modifier,
    action: (ChatAction) -> Unit,
) {
    Surface(
        modifier.fillMaxWidth(),
        color = MaterialTheme.colorScheme.background,
        shadowElevation = 12.dp,
        shape = RoundedCornerShape(topStart = 26.dp, topEnd = 26.dp),
    ) {
        Column(
            Modifier.padding(start = 22.dp, end = 22.dp, top = 11.dp, bottom = 23.dp),
        ) {
            val original = LocalTextStyle.current.copy(localeList = LocaleList(lang))
            val manual = use.sense.startsWith("manual:")
            val scroll = key(use.sense, use.start, use.end) { rememberScrollState() }
            Column(Modifier.weight(1f, fill = false).padding(bottom = 12.dp).verticalScroll(scroll)) {
                Row(verticalAlignment = Alignment.Top) {
                    Text(
                        use.surface, Modifier.weight(1f), style = original,
                        fontWeight = if (manual) FontWeight.Medium else FontWeight.Bold,
                        fontSize = if (manual) 18.sp else 26.sp,
                        lineHeight = if (manual) 28.sp else 36.sp,
                    )
                    IconButton({ action(ChatAction.Select(null)) }) { Icon(Icons.Default.Close, "닫기") }
                }
                val context = if (manual) "문장 뜻 · " else ""
                Text(context + use.meaning, Modifier.padding(vertical = 4.dp), fontSize = 16.sp)
                BaseForm(lang, use)
                Spacer(Modifier.height(12.dp))
                if (alternatives.isNotEmpty()) {
                    Text("겹치는 표현", color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 13.sp)
                    alternatives.forEachIndexed { index, source ->
                        if (index > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        Column(
                            Modifier.fillMaxWidth().clickable(role = Role.Button) { action(ChatAction.Select(source)) }
                                .heightIn(min = 48.dp).padding(vertical = 8.dp),
                        ) {
                            Text(source.usage.surface, style = original, fontSize = 16.sp, lineHeight = 23.sp)
                            Text(source.usage.meaning, color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 13.sp)
                        }
                    }
                }
            }
            Button(
                { action(ChatAction.Save) },
                Modifier.fillMaxWidth().heightIn(min = 50.dp),
                enabled = !saving,
                shape = RoundedCornerShape(15.dp),
            ) {
                val icon = if (collectionAction == CollectionAction.Open) Icons.Default.Check else Icons.Default.Add
                Icon(icon, null, Modifier.size(18.dp))
                Spacer(Modifier.width(6.dp))
                Text(collectionAction.label)
            }
        }
    }
}
