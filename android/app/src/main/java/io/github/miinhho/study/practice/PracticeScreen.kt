package io.github.miinhho.study.practice

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import io.github.miinhho.study.ui.ReviewBanner
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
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
    sentenceReview: () -> Unit = {},
    browse: (String?, Int) -> Unit,
) {
    val rows = state.categoryRows
    LazyColumn(contentPadding = PaddingValues(bottom = 28.dp)) {
        item(key = "recommendations", contentType = "recommendations") {
            if (state.highlights.isEmpty()) {
                PracticeEmpty(state.counts, 0, settings) { browse(null, 1) }
            } else {
                PracticeCarousel(state.highlights, open)
            }
        }
        state.sentenceDue?.let { due ->
            item(key = "review") {
                Box(Modifier.padding(horizontal = 21.dp).padding(top = 16.dp)) {
                    ReviewBanner("문장 복습", due, sentenceReview, "문장 복습 완료") { Icon(Icons.Outlined.ChatBubbleOutline, null) }
                }
            }
        }
        item(key = "categories") { PracticeHeader(rows.isNotEmpty()) { browse(null, 0) } }
        items(rows, key = { "row:${it.first().first}" }, contentType = { "categories-row" }) { pair ->
            Row(Modifier.padding(horizontal = 21.dp).padding(bottom = 12.dp), Arrangement.spacedBy(12.dp)) {
                for ((name, count) in pair) {
                    CategoryCard(name, count, Modifier.weight(1f)) { browse(name, 0) }
                }
            }
        }
        item(key = "shortcuts", contentType = "shortcuts") {
            Column(Modifier.padding(horizontal = 21.dp).padding(top = 4.dp)) {
                Shortcut("완료한 실습", Icons.Outlined.CheckCircle) { browse(null, 1) }
                HorizontalDivider()
                Shortcut("저장한 실습", Icons.Outlined.BookmarkBorder, state.counts.saved) { browse(null, 2) }
            }
        }
    }
}

@Composable
private fun PracticeHeader(hasCategories: Boolean, browse: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(start = 21.dp, end = 13.dp, top = 12.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        if (hasCategories) {
            Text("상황별 실습", Modifier.semantics { heading() }, fontWeight = FontWeight.Bold, fontSize = 17.sp)
        } else Spacer(Modifier.weight(1f))
        TextButton(onClick = browse) {
            Text("전체 보기", fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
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
