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
    val (label, icon) = when {
        counts.total == 0 -> "이 상황의 실습은 아직 없어요." to Icons.Outlined.CloudDownload
        filter == 1 -> "완료한 실습이 없어요." to Icons.Outlined.RadioButtonUnchecked
        filter == 2 -> "저장한 실습이 없어요." to Icons.Outlined.BookmarkBorder
        else -> "모든 실습을 완료했어요." to Icons.Outlined.CheckCircle
    }
    PracticeMessage(label, settings != null, icon) {
        if (counts.pending > 0) {
            TextButton(onClick = { switch(0) }) { Text("할 실습 보기") }
        } else if (settings == null && counts.completed > 0) {
            TextButton(onClick = { switch(1) }) { Text("완료한 실습 보기") }
        }
    }
}

@Composable
internal fun WaitingForPractices(settings: (() -> Unit)? = null) {
    PracticeMessage("아직 받은 실습이 없어요.", settings != null, Icons.Outlined.CloudDownload) {
        if (settings != null) {
            Text("앱을 다시 설치했다면 학습을 시작하기 전에 동기화 설정에서 PC 기록을 복원하세요.",
                fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            androidx.compose.material3.Button(onClick = settings) { Text("동기화 설정 열기") }
        } else {
            Text("설정에서 동기화 상태를 확인해 주세요.", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun PracticeMessage(label: String, framed: Boolean, icon: ImageVector, action: @Composable () -> Unit) {
    Column(
        Modifier.fillMaxWidth().then(
            if (!framed) Modifier else Modifier.padding(horizontal = 21.dp)
                .background(MaterialTheme.colorScheme.surfaceContainer, RoundedCornerShape(22.dp)),
        ).heightIn(min = 192.dp).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Icon(icon, null, Modifier.size(34.dp), MaterialTheme.colorScheme.primary)
        Text(label, fontWeight = FontWeight.SemiBold, fontSize = 17.sp)
        action()
    }
}
