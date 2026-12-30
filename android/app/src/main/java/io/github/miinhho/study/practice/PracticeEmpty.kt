package io.github.miinhho.study.practice

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.BookmarkBorder
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.RadioButtonUnchecked
import androidx.compose.material.icons.outlined.CloudDownload
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import io.github.miinhho.study.analytics.exposureModifier
import androidx.compose.runtime.remember
import io.github.miinhho.study.analytics.Ux
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Composable
internal fun PracticeEmpty(counts: PracticeCounts, filter: Int, settings: (() -> Unit)? = null, switch: (Int) -> Unit) {
    if (counts.waiting) {
        WaitingForPractices(settings)
        return
    }
    val (label, icon, reason) = when {
        counts.total == 0 -> Triple("이 상황의 실습은 아직 없어요.", Icons.Outlined.CloudDownload, "no_category_items")
        filter == 1 -> Triple("완료한 실습이 없어요.", Icons.Outlined.RadioButtonUnchecked, "no_completed")
        filter == 2 -> Triple("저장한 실습이 없어요.", Icons.Outlined.BookmarkBorder, "no_saved")
        else -> Triple("모든 실습을 완료했어요.", Icons.Outlined.CheckCircle, "all_done")
    }
    PracticeMessage(label, settings != null, icon, reason) { choose ->
        if (counts.pending > 0) {
            TextButton(onClick = { choose("pending"); switch(0) }) { Text("할 실습 보기") }
        } else if (counts.completed > 0) {
            TextButton(onClick = { choose("completed"); switch(1) }) { Text("완료한 실습 보기") }
        }
    }
}

@Composable
internal fun WaitingForPractices(settings: (() -> Unit)? = null) {
    PracticeMessage("아직 받은 실습이 없어요.", settings != null, Icons.Outlined.CloudDownload, "waiting") { choose ->
        if (settings != null) {
            Text("앱을 다시 설치했다면 학습을 시작하기 전에 동기화 설정에서 PC 기록을 복원하세요.",
                fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            androidx.compose.material3.Button(onClick = { choose("settings"); settings() }) { Text("동기화 설정 열기") }
        } else {
            Text("설정에서 동기화 상태를 확인해 주세요.", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun PracticeMessage(
    label: String,
    framed: Boolean,
    icon: ImageVector,
    reason: String,
    action: @Composable ((String) -> Unit) -> Unit,
) {
    val seen = remember(reason) {
        var visit: String? = null
        val record = {
            val context = Ux.snapshot()
            if (context.visitId != visit && (context.screen == "practice_home" || context.screen == "browse")) {
                context.emit("empty_state_seen", "reason" to reason)
                visit = context.visitId
            }
        }
        record
    }
    Column(
        exposureModifier(reason, seen).fillMaxWidth().then(
            if (!framed) Modifier else Modifier.padding(horizontal = 21.dp)
                .background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(22.dp)),
        ).heightIn(min = 192.dp).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Icon(icon, null, Modifier.size(34.dp), MaterialTheme.colorScheme.primary)
        Text(label, fontWeight = FontWeight.SemiBold, fontSize = 17.sp)
        action { target ->
            seen()
            Ux.emit("empty_action", "action" to target)
        }
    }
}
