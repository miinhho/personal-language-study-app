package io.github.miinhho.study.books

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.ui.TopBar
import java.time.LocalDate
import java.time.YearMonth
import java.time.format.DateTimeFormatter
import java.util.Locale

private val enHeat = listOf(
    Color(0xFFE5E8E9), Color(0xFFDAE7F6), Color(0xFFA7C7E9), Color(0xFF6297CC), Color(0xFF245894),
)
private val jaHeat = listOf(
    Color(0xFFEEE6E1), Color(0xFFF6DFD0), Color(0xFFEDB89D), Color(0xFFD9825E), Color(0xFFA3422C),
)
private val dateLabel = DateTimeFormatter.ofPattern("yyyy년 M월 d일 EEEE", Locale.KOREAN)

private val enNightHeat = listOf(
    Color(0xFF25303B), Color(0xFF284568), Color(0xFF34608A), Color(0xFF70A6D6), Color(0xFFABD6FF),
)
private val jaNightHeat = listOf(
    Color(0xFF392F2C), Color(0xFF59382F), Color(0xFF814A37), Color(0xFFE48A68), Color(0xFFFFBF9B),
)

@Composable
private fun heatPalette(lang: String): List<Color> {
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

@Composable
fun CalendarScreen(state: StudyState, back: () -> Unit, word: (String) -> Unit, open: (String, Int?) -> Unit) {
    val lang = state.lang
    val today = state.today()
    val scroll = rememberLazyListState()
    var selected by rememberSaveable { mutableStateOf<Long?>(null) }
    val day = selected?.let { LocalDate.ofEpochDay(it).coerceAtMost(today) } ?: today
    val history = remember(state.words, state.practices, state.events) {
        BookHistory(state.words, state.practices, state.events)
    }
    val selectDay: (LocalDate) -> Unit = { selected = if (it == today) null else it.toEpochDay() }
    val records = remember(history, day) { history.records(day.toString()) }
    Column(Modifier.fillMaxSize()) {
        TopBar("수집 기록", back) {
            TextButton(onClick = {
                selected = null
                scroll.requestScrollToItem(0)
            }) { Text("오늘") }
        }
        LazyColumn(state = scroll, contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 24.dp)) {
            item(key = "month", contentType = "month") {
                MonthGrid(lang, today, day, history.counts, history.studyDays, selectDay)
                HorizontalDivider(Modifier.padding(top = 25.dp, bottom = 19.dp))
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                    Text("${day.monthValue}월 ${day.dayOfMonth}일", fontSize = 17.sp, fontWeight = FontWeight.Bold)
                    Text("${"월화수목금토일"[day.dayOfWeek.value - 1]}요일", color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                FlowRow(Modifier.padding(vertical = 12.dp), horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                    DayCount("수집", records.collected.size)
                    DayCount("실습", records.opened.size)
                    DayCount("복습", records.graded.size)
                }
                if (records.empty) EmptyBook("이날은 학습 기록이 없어요.")
            }
            itemsIndexed(
                records.collected, key = { _, entry -> "collected:${entry.id}" }, contentType = { _, _ -> "word" },
            ) { index, item ->
                if (index > 0) HorizontalDivider()
                WordRow(item) { word(item.id) }
            }
            if (records.opened.isNotEmpty()) item(key = "opened", contentType = "label") { GroupLabel("열어 본 실습") }
            itemsIndexed(
                records.opened, key = { _, entry -> entry.eventId }, contentType = { _, _ -> "practice" },
            ) { index, (_, practice) ->
                if (index > 0) HorizontalDivider()
                Column(Modifier.fillMaxWidth().clickable { open(practice.id, null) }.padding(vertical = 14.dp)) {
                    Text(practice.title, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                    practice.lines.firstOrNull()?.let {
                        Text(
                            it.text, Modifier.padding(top = 5.dp), fontSize = 13.sp,
                            maxLines = 1, overflow = TextOverflow.Ellipsis,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            style = LocalTextStyle.current.copy(
                                localeList = androidx.compose.ui.text.intl.LocaleList(practice.lang),
                            ),
                        )
                    }
                }
            }
            if (records.graded.isNotEmpty()) item(key = "graded", contentType = "label") { GroupLabel("복습한 표현") }
            itemsIndexed(
                records.graded, key = { _, entry -> entry.eventId }, contentType = { _, _ -> "word" },
            ) { index, (_, item) ->
                if (index > 0) HorizontalDivider()
                WordRow(item) { word(item.id) }
            }
        }
    }
}

@Composable
private fun DayCount(label: String, count: Int) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(label, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(" $count", fontSize = 14.sp, fontWeight = FontWeight.Bold)
    }
}

@Composable
private fun GroupLabel(label: String) {
    Text(
        label, Modifier.padding(top = 18.dp).semantics { heading() }, fontSize = 13.sp,
        fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Composable
private fun MonthGrid(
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
