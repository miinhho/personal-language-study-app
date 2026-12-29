package io.github.miinhho.study.books

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.*
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.util.Locale

private val enHeat = listOf(
    Color(0xFFE5E8E9), Color(0xFFDAE7F6), Color(0xFFA7C7E9), Color(0xFF6297CC), Color(0xFF245894),
)
private val jaHeat = listOf(
    Color(0xFFEEE6E1), Color(0xFFF6DFD0), Color(0xFFEDB89D), Color(0xFFD9825E), Color(0xFFA3422C),
)
internal val dateLabel = DateTimeFormatter.ofPattern("yyyy년 M월 d일 EEEE", Locale.KOREAN)

private val enNightHeat = listOf(
    Color(0xFF25303B), Color(0xFF284568), Color(0xFF34608A), Color(0xFF70A6D6), Color(0xFFABD6FF),
)
private val jaNightHeat = listOf(
    Color(0xFF392F2C), Color(0xFF59382F), Color(0xFF814A37), Color(0xFFE48A68), Color(0xFFFFBF9B),
)

@Composable
internal fun heatPalette(lang: String): List<Color> {
    val dark = MaterialTheme.colorScheme.surface.luminance() < .5f
    return if (lang == "ja") {
        if (dark) jaNightHeat else jaHeat
    } else {
        if (dark) enNightHeat else enHeat
    }
}

@Composable
internal fun RecentHeatmap(lang: String, today: LocalDate, counts: Map<String, Int>, calendar: () -> Unit) {
    val colors = heatPalette(lang)
    val weeks = remember(today) { recentWeeks(today) }
    val months = remember(weeks, today) { weeks.flatten().filter { it <= today }.map { it.monthValue }.distinct() }
    // Keep individual date descriptions separate instead of merging 126
    // descriptions into the click target's announcement.
    Column(
        Modifier.fillMaxWidth().pointerInput(calendar) { detectTapGestures { calendar() } }
            .semantics {
                role = Role.Button
                contentDescription = "수집 기록 상세 보기"
                onClick {
                    calendar()
                    true
                }
            },
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            weeks.forEach { week ->
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    week.forEach { date ->
                        val cell = Modifier.fillMaxWidth().aspectRatio(1f)
                        if (date > today) {
                            Spacer(cell)
                        } else {
                            val count = counts[date.toString()] ?: 0
                            Box(
                                cell.background(colors[count.coerceAtMost(4)], RoundedCornerShape(3.dp))
                                    .semantics { contentDescription = "${date.format(dateLabel)} 수집 ${count}개" },
                            )
                        }
                    }
                }
            }
        }
        Row(Modifier.fillMaxWidth().padding(top = 8.dp), horizontalArrangement = Arrangement.SpaceBetween) {
            months.forEach { month ->
                Text("${month}월", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}
