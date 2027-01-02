package io.github.miinhho.study.practice

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Composable
internal fun PracticeScreen(
    state: PracticeUiState,
    open: (String) -> Unit,
    settings: () -> Unit,
    arrange: (String) -> Unit = {},
    browse: (String?, Int) -> Unit,
) {
    val rows = state.categoryRows
    LazyColumn(contentPadding = PaddingValues(bottom = 28.dp)) {
        item(key = "title", contentType = "title") {
            PracticeHeader { browse(null, 0) }
        }
        item(key = "recommendations", contentType = "recommendations") {
            if (state.highlights.isEmpty()) {
                PracticeEmpty(state.counts, 0, settings) { browse(null, 1) }
            } else {
                PracticeCarousel(state.highlights, open)
            }
        }
        state.recent?.let { recent ->
            item(key = "recent", contentType = "recent") {
                Row(
                    Modifier.fillMaxWidth().padding(horizontal = 21.dp).padding(top = 12.dp)
                        .clickable(role = Role.Button) { arrange(recent.id) }.padding(vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    val accent = MaterialTheme.colorScheme.primary
                    Icon(Icons.Outlined.CheckCircle, null, tint = accent)
                    Column(Modifier.weight(1f)) {
                        Text(recent.title, style = MaterialTheme.typography.titleSmall)
                        Text("문장 배열로 연습", style = MaterialTheme.typography.bodySmall, color = accent)
                    }
                    Icon(Icons.Default.ChevronRight, null, tint = accent)
                }
            }
        }
        if (rows.isNotEmpty()) item(key = "categories", contentType = "categories") {
            Text(
                "상황별 실습",
                Modifier.padding(horizontal = 21.dp).padding(top = 28.dp, bottom = 14.dp).semantics { heading() },
                fontWeight = FontWeight.Bold, fontSize = 17.sp,
            )
        }
        items(rows, key = { "row:${it.first().first}" }, contentType = { "categories-row" }) { pair ->
            Row(Modifier.padding(horizontal = 21.dp).padding(bottom = 12.dp), Arrangement.spacedBy(12.dp)) {
                for ((name, count) in pair) {
                    CategoryCard(name, count, Modifier.weight(1f)) { browse(name, 0) }
                }
            }
        }
        item(key = "shortcuts", contentType = "shortcuts") {
            Column(Modifier.padding(horizontal = 21.dp).padding(top = 14.dp)) {
                Shortcut("완료한 실습", Icons.Outlined.CheckCircle) { browse(null, 1) }
                HorizontalDivider()
                Shortcut("저장한 실습", Icons.Outlined.BookmarkBorder, state.counts.saved) { browse(null, 2) }
            }
        }
    }
}

@Composable
private fun PracticeHeader(browse: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(start = 21.dp, end = 13.dp, bottom = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text("실습", Modifier.semantics { heading() }, style = MaterialTheme.typography.headlineLarge)
        TextButton(onClick = browse) {
            Text("전체 탐색", fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
            Icon(Icons.Default.ChevronRight, null, Modifier.size(17.dp))
        }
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
}
