package io.github.miinhho.study.books

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.time.LocalDate
import java.time.YearMonth

@Composable
internal fun MonthGrid(
    lang: String,
    today: LocalDate,
    day: LocalDate,
    counts: Map<String, Int>,
    studyDays: Set<String>,
    select: (LocalDate) -> Unit,
) {
    val colors = heatPalette(lang)
    val month = YearMonth.from(day)
    val rows = remember(month) { monthRows(month) }
    Row(
        Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        IconButton(onClick = { select(month.minusMonths(1).atDay(1)) }) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowLeft, "이전 달")
        }
        Text("${month.year}년 ${month.monthValue}월", fontSize = 19.sp, fontWeight = FontWeight.Bold)
        IconButton(
            enabled = month < YearMonth.from(today),
            onClick = { select(month.plusMonths(1).atDay(1)) },
        ) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, "다음 달")
        }
    }
    Row(Modifier.padding(top = 8.dp, bottom = 9.dp), horizontalArrangement = Arrangement.spacedBy(1.dp)) {
        "월화수목금토일".forEach {
            Text(
                it.toString(), Modifier.weight(1f), fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center,
            )
        }
    }
    Column(verticalArrangement = Arrangement.spacedBy(1.dp)) {
        rows.forEach { week ->
            Row(horizontalArrangement = Arrangement.spacedBy(1.dp)) {
                week.forEach { date ->
                    if (date == null) {
                        Spacer(Modifier.weight(1f))
                    } else {
                        val id = date.toString()
                        val count = counts[id] ?: 0
                        MonthDay(
                            date, count, colors[count.coerceAtMost(4)], id in studyDays,
                            selected = date == day, isToday = date == today, future = date > today,
                            select = select, modifier = Modifier.weight(1f),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun MonthDay(
    date: LocalDate,
    count: Int,
    fill: Color,
    studied: Boolean,
    selected: Boolean,
    isToday: Boolean,
    future: Boolean,
    select: (LocalDate) -> Unit,
    modifier: Modifier,
) {
    val description = "${date.format(dateLabel)} 수집 ${count}개" +
        if (studied) ", 학습 기록 있음" else ""
    val shape = RoundedCornerShape(9.dp)
    val outline = if (selected) {
        Modifier.border(2.dp, MaterialTheme.colorScheme.primary, shape).padding(3.dp)
    } else Modifier.padding(3.dp)
    Box(
        modifier.alpha(if (future) .28f else 1f)
            .selectable(selected, enabled = !future, role = Role.Button) { select(date) }
            .semantics { contentDescription = description }
            .then(outline).heightIn(min = 36.dp).background(fill, shape),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            date.dayOfMonth.toString(), fontSize = 13.sp,
            color = if (fill.luminance() < .18f) Color.White else Color.Black,
            fontWeight = if (isToday) FontWeight.Bold else FontWeight.Medium,
            textDecoration = if (isToday) TextDecoration.Underline else null,
        )
        if (studied && count == 0) {
            Box(
                Modifier.align(Alignment.BottomCenter).padding(bottom = 3.dp)
                    .size(4.dp).background(MaterialTheme.colorScheme.primary, CircleShape),
            )
        }
    }
}
