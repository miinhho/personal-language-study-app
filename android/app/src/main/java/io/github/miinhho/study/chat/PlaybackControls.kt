package io.github.miinhho.study.chat

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Replay
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SkipPrevious
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Line

@Composable
private fun PlaybackProgress(lines: List<Line>, position: State<Playback>, metrics: PlaybackMetrics?) {
    val colors = MaterialTheme.colorScheme
    val count = lines.size
    fun Playback.fraction(index: Int) = when {
        index in finished -> 1f
        index == line -> (offset.toFloat() / lines[index].text.length).coerceIn(0f, 1f)
        else -> 0f
    }
    Canvas(
        Modifier.fillMaxWidth().height(5.dp).semantics {
            val playback = position.value
            contentDescription = "전체 ${count}문장 중 ${playback.line + 1}번째 문장"
            val total = lines.indices.fold(0f) { sum, i -> sum + playback.fraction(i) }
            progressBarRangeInfo = ProgressBarRangeInfo(total / count, 0f..1f)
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
            bar(if (index == playback.line) colors.secondaryContainer else colors.outlineVariant, 1f)
            val fill = playback.fraction(index)
            if (fill > 0f) bar(colors.primary, fill)
            metrics?.drawn(index, fill)
        }
    }
}

@Composable
internal fun PlaybackControls(
    lines: List<Line>,
    speed: Float,
    playback: PlayingLine,
    position: State<Playback>,
    bookmarked: Boolean,
    metrics: PlaybackMetrics?,
    action: (ChatAction) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    HorizontalDivider(color = colors.outlineVariant)
    Column(Modifier.padding(start = 20.dp, end = 20.dp, top = 14.dp, bottom = 8.dp)) {
        PlaybackProgress(lines, position, metrics)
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
            val replay by remember(position, lines) {
                derivedStateOf {
                    position.value.canReplay(lines)
                }
            }
            FilledIconButton(
                { action(if (playback.playing) ChatAction.Pause else ChatAction.Play) },
                Modifier.size(54.dp),
                shape = CircleShape,
            ) {
                if (playback.playing) Icon(Icons.Default.Pause, "일시정지")
                else if (replay) Icon(Icons.Default.Replay, "처음부터 다시 재생")
                else Icon(Icons.Default.PlayArrow, "재생")
            }
            IconButton(
                { action(ChatAction.Seek(playback.line + 1)) },
                enabled = playback.line < lines.lastIndex,
            ) { Icon(Icons.Default.SkipNext, "다음 문장") }
            IconToggleButton(checked = bookmarked, onCheckedChange = { action(ChatAction.Bookmark) }) {
                Icon(if (bookmarked) Icons.Filled.Bookmark else Icons.Outlined.BookmarkBorder, "실습 저장")
            }
        }
    }
}
