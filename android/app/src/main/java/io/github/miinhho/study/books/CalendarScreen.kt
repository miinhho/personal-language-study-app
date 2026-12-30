package io.github.miinhho.study.books

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.ui.TopBar
import java.time.LocalDate
import java.time.YearMonth

internal fun historyAge(today: LocalDate, day: LocalDate) = when (today.toEpochDay() - day.toEpochDay()) {
    0L -> "today"
    in 1L..7L -> "week"
    else -> "older"
}

// Month arrows also select a day, always the first of the adjacent month.
// A tap on day 1 in the displayed grid is a different action.
internal fun gridAction(displayed: LocalDate, target: LocalDate) = when {
    YearMonth.from(displayed) == YearMonth.from(target) -> "day"
    target < displayed -> "month_prev"
    else -> "month_next"
}

@Composable
internal fun CalendarScreen(state: CalendarUiState, back: () -> Unit, word: (String) -> Unit, open: (String, Int?) -> Unit) {
    val lang = state.lang
    val today = state.today
    val scroll = rememberLazyListState()
    var selected by rememberSaveable { mutableStateOf<Long?>(null) }
    val day = selected?.let { LocalDate.ofEpochDay(it).coerceAtMost(today) } ?: today
    val history = state.history
    fun selectDay(target: LocalDate, via: String) {
        selected = if (target == today) null else target.toEpochDay()
        Ux.emit("history_selected", "via" to via, "age" to historyAge(today, target),
            "has_records" to !history.records(target.toString()).empty)
    }
    fun openRecord(kind: String) {
        Ux.emit("history_opened", "kind" to kind, "age" to historyAge(today, day))
    }
    val records = remember(history, day) { history.records(day.toString()) }
    Column(Modifier.fillMaxSize()) {
        TopBar("수집 기록", back) {
            TextButton(onClick = {
                selectDay(today, "today")
                scroll.requestScrollToItem(0)
            }) { Text("오늘") }
        }
        LazyColumn(state = scroll, contentPadding = PaddingValues(start = 21.dp, end = 21.dp, bottom = 24.dp)) {
            item(key = "month", contentType = "month") {
                MonthGrid(lang, today, day, history.counts, history.studyDays) { selectDay(it, gridAction(day, it)) }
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
                WordRow(item) {
                    openRecord("collected")
                    word(item.id)
                }
            }
            if (records.opened.isNotEmpty()) item(key = "opened", contentType = "label") { GroupLabel("열어 본 실습") }
            itemsIndexed(
                records.opened, key = { _, practice -> "opened:${practice.id}" }, contentType = { _, _ -> "practice" },
            ) { index, practice ->
                if (index > 0) HorizontalDivider()
                Column(Modifier.fillMaxWidth().clickable {
                    openRecord("practice")
                    Ux.emit("source_followed", "origin" to "calendar", "target" to "practice")
                    open(practice.id, null)
                }.padding(vertical = 14.dp)) {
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
                records.graded, key = { _, entry -> "graded:${entry.eventId}" }, contentType = { _, _ -> "word" },
            ) { index, (_, item) ->
                if (index > 0) HorizontalDivider()
                WordRow(item) {
                    openRecord("graded")
                    word(item.id)
                }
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
