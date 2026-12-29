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
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.CloudDownload
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Composable
internal fun PracticeEmpty(counts: PracticeCounts, filter: Int, settings: (() -> Unit)? = null, switch: (Int) -> Unit) {
    if (counts.waiting) {
        WaitingForPractices(settings)
        return
    }
    val label = when {
        counts.total == 0 -> "이 상황의 실습은 아직 없어요."
        filter == 1 -> "열어 본 실습이 없어요."
        filter == 2 -> "저장한 실습이 없어요."
        else -> "새 실습을 모두 봤어요."
    }
    PracticeMessage(label, settings != null, counts.total == 0) {
        if (counts.fresh > 0) {
            TextButton(onClick = { switch(0) }) { Text("새 실습 보기") }
        } else if (counts.seen > 0) {
            TextButton(onClick = { switch(1) }) { Text("학습 기록 보기") }
        }
    }
}

@Composable
internal fun WaitingForPractices(settings: (() -> Unit)? = null) {
    PracticeMessage("아직 받은 실습이 없어요.", settings != null, download = true) {
        if (settings != null) {
            androidx.compose.material3.Button(onClick = settings) { Text("동기화 설정 열기") }
        } else {
            Text("설정에서 동기화 상태를 확인해 주세요.", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun PracticeMessage(label: String, framed: Boolean, download: Boolean, action: @Composable () -> Unit) {
    Column(
        Modifier.fillMaxWidth().then(
            if (!framed) Modifier else Modifier.padding(horizontal = 21.dp)
                .background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(22.dp)),
        ).heightIn(min = 192.dp).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Icon(
            if (download) Icons.Outlined.CloudDownload else Icons.Outlined.CheckCircle,
            null, Modifier.size(34.dp), MaterialTheme.colorScheme.primary,
        )
        Text(label, fontWeight = FontWeight.SemiBold, fontSize = 17.sp)
        action()
    }
}
