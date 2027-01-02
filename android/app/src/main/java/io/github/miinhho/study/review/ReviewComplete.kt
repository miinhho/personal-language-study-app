package io.github.miinhho.study.review

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Composable
internal fun ReviewComplete(count: Int, reduceMotion: Boolean, finish: () -> Unit) {
    Column(Modifier.fillMaxSize().padding(horizontal = 22.dp, vertical = 16.dp)) {
        Column(
            Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState()),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            if (count > 0) {
                CheckedCards(reduceMotion)
                Text("복습 완료", Modifier.padding(top = 12.dp), fontSize = 22.sp, fontWeight = FontWeight.Bold)
                Text(
                    "${count}개 표현", Modifier.padding(top = 8.dp),
                    fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            } else {
                Text("지금 복습할 표현이 없어요.", fontSize = 17.sp)
            }
        }
        ReviewButton("마치기", finish)
    }
}

@Composable
private fun CheckedCards(reduceMotion: Boolean) {
    val still = reduceMotion || LocalInspectionMode.current
    val time = remember(still) { Animatable(if (still) 1f else 0f) }
    LaunchedEffect(still) {
        if (!still) time.animateTo(1f, tween(1000, easing = LinearEasing))
    }
    val checkInk = MaterialTheme.colorScheme.onPrimary
    val accent = MaterialTheme.colorScheme.primary
    val pale = MaterialTheme.colorScheme.secondaryContainer
    Canvas(Modifier.size(199.dp)) {
        val gather = (1 - time.value / 0.67f).coerceAtLeast(0f)
        val spread = gather * gather
        val check = ((time.value - 0.45f) / 0.4f).coerceIn(0f, 1f)
        scale(size.minDimension / 199f) {
            repeat(2) { index ->
                val side = if (index == 0) -1f else 1f
                translate(side * 37 * spread, -22 * spread) {
                    rotate(side * (10 + 15 * spread)) {
                        drawRoundRect(pale, center - Offset(44f, 55f), Size(88f, 110f), CornerRadius(16f))
                        if (side > 0) {
                            drawRoundRect(
                                accent.copy(alpha = 0.36f), center - Offset(44f, 55f),
                                Size(88f, 110f), CornerRadius(16f),
                            )
                        }
                    }
                }
            }
            translate(0f, 25 * spread) {
                drawRoundRect(accent, center - Offset(46f, 56f), Size(92f, 113f), CornerRadius(16f))
                val ink = checkInk.copy(alpha = 0.4f)
                drawLine(ink, center - Offset(28f, 39f), center - Offset(8f, 39f), 3.5f, StrokeCap.Round)
                drawLine(ink, center + Offset(-14f, 40f), center + Offset(14f, 40f), 3.5f, StrokeCap.Round)
                if (check > 0f) {
                    val start = center - Offset(26f, 1f)
                    val bend = start + Offset(18f, 18f) * (check * 3).coerceAtMost(1f)
                    val end = bend + Offset(33f, -34f) * ((check * 3 - 1) / 2).coerceAtLeast(0f)
                    drawLine(checkInk, start, bend, 7.5f, StrokeCap.Round)
                    drawLine(checkInk, bend, end, 7.5f, StrokeCap.Round)
                }
            }
        }
    }
}
