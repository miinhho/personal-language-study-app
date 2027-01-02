package io.github.miinhho.study.ui

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Composable
internal fun ReviewBanner(
    title: String,
    due: Int,
    start: () -> Unit,
    completed: String = "복습 완료",
    icon: @Composable () -> Unit,
) {
    if (due == 0) {
        Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) { ReviewDoneLabel(completed) }
        return
    }
    Surface(
        onClick = start, shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.primaryContainer, contentColor = MaterialTheme.colorScheme.primary,
    ) {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(horizontal = 16.dp, vertical = 10.dp),
            horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically,
        ) {
            icon()
            Text(title, Modifier.weight(1f), fontWeight = FontWeight.Bold, fontSize = 15.sp)
            Text("${due}개", fontWeight = FontWeight.Bold, fontSize = 15.sp)
            Icon(Icons.AutoMirrored.Filled.ArrowForward, null, Modifier.size(19.dp))
        }
    }
}

@Composable
internal fun ReviewDoneLabel(label: String = "복습 완료") {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Row(
        Modifier.heightIn(min = 48.dp), horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(Icons.Default.Check, null, Modifier.size(18.dp), tint = muted)
        Text(label, color = muted, fontSize = 14.sp)
    }
}
