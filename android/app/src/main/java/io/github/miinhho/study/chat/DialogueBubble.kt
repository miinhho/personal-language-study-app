package io.github.miinhho.study.chat

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.automirrored.outlined.PlaylistAdd
import androidx.compose.material.icons.filled.RepeatOne
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Usage

@Composable
internal fun DialogueBubble(
    practice: Practice,
    index: Int,
    line: Line,
    mask: Boolean,
    furigana: Boolean,
    translation: Boolean,
    active: Boolean,
    speaking: Boolean,
    looping: Boolean,
    selected: Usage?,
    action: (ChatAction) -> Unit,
) {
    val mine = line.mine
    val colors = MaterialTheme.colorScheme
    val shape = RoundedCornerShape(if (mine) 19.dp else 5.dp, if (mine) 5.dp else 19.dp, 19.dp, 19.dp)
    var revealed by rememberSaveable(mask) { mutableStateOf(false) }
    val hidden = mine && mask && !revealed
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
                    TextButton({
                        if (!revealed) Ux.emit("masked_line_revealed")
                        revealed = true
                    }) { Text("•••　대사 보기") }
                } else {
                    OriginalText(practice, index, selected, furigana) { source, method ->
                        action(ChatAction.Select(source, method))
                    }
                    if (translation) {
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
                    action(if (speaking) ChatAction.Pause else ChatAction.PlayLine(index))
                }) {
                    if (speaking) Wave()
                    else Icon(
                        Icons.AutoMirrored.Filled.VolumeUp, "문장 재생", Modifier.size(18.dp),
                        tint = if (active) colors.primary else colors.onSurfaceVariant,
                    )
                }
                IconToggleButton(
                    checked = looping,
                    onCheckedChange = { action(ChatAction.Loop(index)) },
                    colors = IconButtonDefaults.iconToggleButtonColors(
                        contentColor = colors.onSurfaceVariant,
                        checkedContainerColor = colors.primaryContainer,
                        checkedContentColor = colors.primary,
                    ),
                ) {
                    Icon(Icons.Default.RepeatOne, "한 문장 반복", Modifier.size(20.dp))
                }
                if (!hidden) {
                    IconButton({ action(ChatAction.Select(practice.wholeLine(index), "whole_line")) }) {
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
