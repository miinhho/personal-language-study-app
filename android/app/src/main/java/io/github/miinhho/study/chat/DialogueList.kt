package io.github.miinhho.study.chat

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source

internal data class PlayingLine(val line: Int, val playing: Boolean, val repeating: Boolean)

@Composable
internal fun DialogueList(
    practice: Practice,
    settings: Settings,
    playback: PlayingLine,
    selected: Source?,
    completed: Boolean,
    canArrange: Boolean,
    completionPending: Boolean,
    modifier: Modifier,
    action: (ChatAction) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    val list = rememberLazyListState()
    // A fresh masking round must also hide lines currently outside the viewport.
    val revealed = rememberSaveable(practice.id, settings.mask) { mutableStateOf(emptyList<Int>()) }
    val focus = selected?.line ?: playback.line
    val previousLine = remember(practice.id) { mutableStateOf<Int?>(null) }
    // A repeated line can move out of view without a playback event when earlier bubbles expand.
    LaunchedEffect(
        playback.line, selected?.line, playback.playing,
        settings.translation, settings.mask, settings.furigana,
    ) {
        val moved = previousLine.value != playback.line
        previousLine.value = playback.line
        // Closing a sheet or pausing for a native selection must not scroll back to the speaker.
        if (!moved && selected == null && !playback.playing) return@LaunchedEffect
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
            DialogueBubble(
                practice, index, line,
                hidden = line.mine && settings.mask && index !in revealed.value,
                reveal = { revealed.value += index },
                furigana = settings.furigana,
                translation = settings.translation,
                active = active,
                speaking = active && playback.playing,
                looping = active && playback.repeating,
                selected = selected?.takeIf { it.line == index }?.usage,
                action = action,
            )
        }
        item(key = "completion", contentType = "completion") {
            if (canArrange) {
                Button(
                    onClick = { action(ChatAction.Arrange) },
                    enabled = !completionPending,
                    modifier = Modifier.fillMaxWidth(),
                ) { Text("문장 배열") }
            }
            PracticeCompletion(completed, enabled = !completionPending) { action(ChatAction.SetCompleted(it)) }
        }
    }
}

@Composable
private fun PracticeCompletion(completed: Boolean, enabled: Boolean, setCompleted: (Boolean) -> Unit) {
    if (!completed) {
        Button(onClick = { setCompleted(true) }, enabled = enabled, modifier = Modifier.fillMaxWidth()) {
            Text("실습 완료")
        }
        return
    }
    Row(
        Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(Icons.Filled.CheckCircle, null, tint = MaterialTheme.colorScheme.primary)
        Text("완료한 실습", Modifier.weight(1f), style = MaterialTheme.typography.titleSmall)
        TextButton(onClick = { setCompleted(false) }, enabled = enabled) { Text("완료 취소") }
    }
}
