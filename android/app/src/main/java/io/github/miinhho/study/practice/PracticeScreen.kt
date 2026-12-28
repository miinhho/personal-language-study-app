package io.github.miinhho.study.practice

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.CloudDownload
import androidx.compose.material.icons.outlined.Coffee
import androidx.compose.material.icons.outlined.DirectionsBus
import androidx.compose.material.icons.outlined.History
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.LocalHospital
import androidx.compose.material.icons.outlined.LocalPostOffice
import androidx.compose.material.icons.outlined.Luggage
import androidx.compose.material.icons.outlined.MusicNote
import androidx.compose.material.icons.outlined.People
import androidx.compose.material.icons.outlined.Restaurant
import androidx.compose.material.icons.outlined.School
import androidx.compose.material.icons.outlined.ShoppingBag
import androidx.compose.material.icons.outlined.Train
import androidx.compose.material.icons.outlined.WorkOutline
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.text
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.StudyState

internal fun categoryIcon(name: String): ImageVector = when (CoverMotif.match(name)) {
    CoverMotif.BUS -> Icons.Outlined.DirectionsBus
    CoverMotif.RAIL -> Icons.Outlined.Train
    CoverMotif.TRAVEL -> Icons.Outlined.Luggage
    CoverMotif.COFFEE -> Icons.Outlined.Coffee
    CoverMotif.MEAL -> Icons.Outlined.Restaurant
    CoverMotif.SHOP -> Icons.Outlined.ShoppingBag
    CoverMotif.WORK -> Icons.Outlined.WorkOutline
    CoverMotif.STUDY -> Icons.Outlined.School
    CoverMotif.HEALTH -> Icons.Outlined.LocalHospital
    CoverMotif.HOME -> Icons.Outlined.Home
    CoverMotif.FRIENDS -> Icons.Outlined.People
    CoverMotif.LEISURE -> Icons.Outlined.MusicNote
    CoverMotif.SERVICES -> Icons.Outlined.LocalPostOffice
    CoverMotif.DIALOGUE -> Icons.Outlined.ChatBubbleOutline
}

@Composable
fun PracticeScreen(state: StudyState, open: (String) -> Unit, settings: () -> Unit, browse: (String?, Int) -> Unit) {
    val catalog = remember(state) { PracticeCatalog(state) }
    val picks = catalog.highlights
    val counts = remember(catalog) { catalog.fresh.groupingBy { it.category }.eachCount() }
    val rows = remember(catalog) { catalog.all.map { it.category }.distinct().chunked(2) }
    val palette = MaterialTheme.colorScheme

    LazyColumn(contentPadding = PaddingValues(bottom = 18.dp)) {
        item(key = "title", contentType = "title") {
            Row(
                Modifier.fillMaxWidth().padding(start = 21.dp, end = 13.dp, bottom = 13.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("실습", Modifier.semantics { heading() }, style = MaterialTheme.typography.headlineLarge)
                TextButton(onClick = { browse(null, 0) }) {
                    Text("전체 탐색", fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                    Icon(Icons.Default.ChevronRight, null, Modifier.size(17.dp))
                }
            }
        }
        item(key = "recommendations", contentType = "recommendations") {
            if (picks.isEmpty()) {
                PracticeEmpty(catalog, 0, settings) { browse(null, 1) }
            } else {
                Text(
                    if (catalog.today.isEmpty()) "추천 실습" else "오늘의 실습",
                    Modifier.padding(horizontal = 21.dp).padding(bottom = 12.dp).semantics { heading() },
                    fontWeight = FontWeight.Bold, fontSize = 17.sp,
                )
                val pager = rememberPagerState { picks.size }
                HorizontalPager(
                    state = pager,
                    contentPadding = PaddingValues(start = 21.dp, end = if (picks.size == 1) 21.dp else 48.dp),
                    pageSpacing = 12.dp,
                    key = { picks[it].id },
                ) { index ->
                    val practice = picks[index]
                    Cover(practice) { open(practice.id) }
                }
                if (picks.size > 1) {
                    Row(Modifier.fillMaxWidth().padding(top = 12.dp), Arrangement.spacedBy(5.dp, Alignment.CenterHorizontally)) {
                        repeat(picks.size) { index ->
                            val current = index == pager.currentPage
                            Spacer(
                                Modifier.width(if (current) 18.dp else 6.dp).height(6.dp)
                                    .background(if (current) palette.primary else palette.secondaryContainer, CircleShape),
                            )
                        }
                    }
                }
            }
        }
        if (rows.isNotEmpty()) item(key = "categories", contentType = "categories") {
            Row(
                Modifier.fillMaxWidth().padding(start = 21.dp, end = 21.dp, top = 18.dp, bottom = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text("상황별 실습", fontWeight = FontWeight.Bold, fontSize = 17.sp)
                if (catalog.fresh.isNotEmpty()) {
                    Text("새 실습 ${catalog.fresh.size}", color = palette.onSurfaceVariant, fontSize = 12.sp)
                }
            }
        }
        items(rows, key = { "row:${it.first()}" }, contentType = { "categories-row" }) { pair ->
            Row(Modifier.padding(horizontal = 21.dp).padding(bottom = 10.dp), Arrangement.spacedBy(10.dp)) {
                for (name in pair) {
                    val count = counts[name] ?: 0
                    Surface(
                        onClick = { browse(name, 0) },
                        modifier = Modifier.weight(1f),
                        shape = RoundedCornerShape(17.dp),
                        color = palette.surfaceContainerLowest,
                        border = BorderStroke(1.dp, palette.outlineVariant),
                    ) {
                        Column(
                            Modifier.heightIn(min = 76.dp).padding(horizontal = 15.dp, vertical = 12.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Icon(remember(name) { categoryIcon(name) }, null, Modifier.size(23.dp), palette.primary)
                                if (count > 0) {
                                    Spacer(Modifier.weight(1f))
                                    Spacer(Modifier.size(6.dp).background(palette.primary, CircleShape))
                                    Text(
                                        count.toString(),
                                        Modifier.padding(start = 5.dp).clearAndSetSemantics { contentDescription = "새 실습 $count" },
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = palette.primary,
                                    )
                                }
                            }
                            Text(name, fontWeight = FontWeight.SemiBold, fontSize = 14.sp, lineHeight = 20.sp)
                        }
                    }
                }
                if (pair.size == 1 && rows.size > 1) Spacer(Modifier.weight(1f))
            }
        }
        item(key = "shortcuts", contentType = "shortcuts") {
            Column(Modifier.padding(horizontal = 21.dp).padding(top = 7.dp)) {
                Shortcut("학습 기록", Icons.Outlined.History) { browse(null, 1) }
                Shortcut("저장한 실습", Icons.Outlined.BookmarkBorder, catalog.saved.size) { browse(null, 2) }
            }
        }
    }
}

// Android can break a Korean heading between any two syllables. Keep each
// word together on narrow covers without altering the title read by TalkBack.
private val insideKoreanWord = Regex("(?<=[가-힣])(?=[가-힣])")

@Composable
internal fun Cover(practice: Practice, open: () -> Unit) {
    val scene = practice.coverScene()
    val (pastel, deep) = when (scene.motif) {
        CoverMotif.HOME, CoverMotif.FRIENDS -> Color(0xFFE0EADF) to Color(0xFF234F40)
        CoverMotif.COFFEE, CoverMotif.MEAL -> Color(0xFFEEE1C8) to Color(0xFF66512B)
        CoverMotif.WORK, CoverMotif.STUDY -> Color(0xFFDFE5F3) to Color(0xFF334B72)
        CoverMotif.LEISURE -> Color(0xFFEAE1F1) to Color(0xFF604576)
        CoverMotif.SERVICES -> Color(0xFFDCEBE8) to Color(0xFF315D58)
        else -> if (scene.japanese) Color(0xFFF6DFCE) to Color(0xFF6A3025) else Color(0xFFDCE9F7) to Color(0xFF17385E)
    }
    val dark = MaterialTheme.colorScheme.surface.luminance() < .5f
    val background = if (dark) lerp(MaterialTheme.colorScheme.surface, deep, .58f) else pastel
    val ink = if (dark) pastel else deep
    Surface(onClick = open, color = background, contentColor = ink, shape = RoundedCornerShape(23.dp)) {
        Box(Modifier.fillMaxWidth().heightIn(min = 192.dp)) {
            PracticeIllustration(
                scene, deep,
                Modifier.align(Alignment.BottomEnd).fillMaxWidth(.6f).offset(x = 16.dp, y = 3.dp),
            )
            Column(Modifier.fillMaxWidth(.56f).heightIn(min = 192.dp).padding(start = 20.dp, top = 20.dp, bottom = 20.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Spacer(Modifier.size(6.dp).background(ink, CircleShape))
                    Text(
                        practice.category, Modifier.padding(start = 6.dp), fontSize = 11.sp, lineHeight = 15.sp,
                        fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis,
                    )
                }
                Text(
                    remember(practice.title) { practice.title.replace(insideKoreanWord, "\u2060") },
                    Modifier.padding(top = 10.dp).clearAndSetSemantics { text = AnnotatedString(practice.title) },
                    fontSize = 23.sp,
                    lineHeight = 31.sp,
                    letterSpacing = (-.45).sp,
                    fontWeight = FontWeight.Bold,
                    style = TextStyle(lineBreak = LineBreak.Heading),
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.weight(1f))
                Spacer(Modifier.height(15.dp))
                StartArrow(ink, background)
            }
        }
    }
}

@Composable
internal fun StartArrow(ink: Color, foreground: Color = MaterialTheme.colorScheme.onPrimary) {
    Box(Modifier.size(40.dp).background(ink, CircleShape), contentAlignment = Alignment.Center) {
        Icon(Icons.AutoMirrored.Filled.ArrowForward, null, Modifier.size(19.dp), foreground)
    }
}

@Composable
private fun Shortcut(label: String, icon: ImageVector, count: Int? = null, onClick: () -> Unit) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = onClick).padding(vertical = 15.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(icon, null, Modifier.size(20.dp), muted)
        Text(label, Modifier.weight(1f), fontSize = 14.sp, fontWeight = FontWeight.Medium)
        if (count != null) Text("$count", color = muted, fontSize = 12.sp)
        Icon(Icons.Default.ChevronRight, null, Modifier.size(19.dp), muted)
    }
    HorizontalDivider()
}

@Composable
internal fun PracticeEmpty(catalog: PracticeCatalog, filter: Int, settings: (() -> Unit)? = null, switch: (Int) -> Unit) {
    Column(
        Modifier.fillMaxWidth().then(
            if (settings == null) Modifier else Modifier.padding(horizontal = 21.dp)
                .background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(22.dp)),
        ).heightIn(min = 192.dp).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Icon(
            if (catalog.all.isEmpty()) Icons.Outlined.CloudDownload else Icons.Outlined.CheckCircle,
            null, Modifier.size(34.dp), MaterialTheme.colorScheme.primary,
        )
        val label = when {
            catalog.waiting -> "아직 받은 실습이 없어요."
            catalog.all.isEmpty() -> "이 상황의 실습은 아직 없어요."
            filter == 1 -> "열어 본 실습이 없어요."
            filter == 2 -> "저장한 실습이 없어요."
            else -> "새 실습을 모두 봤어요."
        }
        Text(label, fontWeight = FontWeight.SemiBold, fontSize = 17.sp)
        if (catalog.waiting) {
            if (settings != null) {
                androidx.compose.material3.Button(onClick = settings) { Text("동기화 설정 열기") }
            } else {
                Text("설정에서 동기화 상태를 확인해 주세요.", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        } else if (catalog.fresh.isNotEmpty()) {
            TextButton(onClick = { switch(0) }) { Text("새 실습 보기") }
        } else if (catalog.seen.isNotEmpty()) {
            TextButton(onClick = { switch(1) }) { Text("학습 기록 보기") }
        }
    }
}
