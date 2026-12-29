package io.github.miinhho.study.review

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

private val ratings = listOf("다시", "어려움", "좋음", "쉬움")

@Composable
internal fun Grades(intervals: List<String>, grade: (Int) -> Unit) {
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        val columns = if (maxWidth < 248.dp * LocalDensity.current.fontScale) 2 else 4
        GradeOptions(intervals, columns, grade)
    }
}

@Composable
private fun GradeOptions(intervals: List<String>, columns: Int, grade: (Int) -> Unit) {
    val colors = MaterialTheme.colorScheme
    FlowRow(
        Modifier.fillMaxWidth().padding(bottom = 5.dp),
        maxItemsInEachRow = columns,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        ratings.forEachIndexed { index, label ->
            val rating = index + 1
            val good = rating == 3
            Surface(
                onClick = { grade(rating) },
                modifier = Modifier.weight(1f).semantics { role = Role.Button },
                shape = RoundedCornerShape(14.dp),
                color = if (good) colors.primaryContainer else colors.background,
                contentColor = if (good) colors.primary else colors.onBackground,
                border = if (good) null else BorderStroke(1.dp, colors.outlineVariant),
            ) {
                Column(
                    Modifier.padding(vertical = if (columns == 2) 8.dp else 14.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(
                        label, fontSize = 14.sp, lineHeight = 20.sp, textAlign = TextAlign.Center,
                        fontWeight = FontWeight.Bold,
                    )
                    Text(
                        intervals[index], color = if (good) colors.primary else colors.onSurfaceVariant,
                        fontSize = 12.sp, lineHeight = 16.sp, textAlign = TextAlign.Center,
                    )
                }
            }
        }
    }
}
