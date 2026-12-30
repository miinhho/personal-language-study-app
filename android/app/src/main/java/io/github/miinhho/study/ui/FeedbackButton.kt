package io.github.miinhho.study.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Feedback
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.analytics.Ux

internal val LocalFeedback = staticCompositionLocalOf<((attachScreen: Boolean) -> Unit)?> { null }

@Composable
internal fun FeedbackButton() {
    val start = LocalFeedback.current ?: return
    var open by remember { mutableStateOf(false) }
    IconButton({
        open = true
        Ux.emit("feedback_action", "action" to "dialog")
    }) { Icon(Icons.Outlined.Feedback, "의견 보내기") }
    if (open) FeedbackDialog({
        open = false
        Ux.emit("feedback_action", "action" to "cancel")
    }) { attach ->
        open = false
        start(attach)
    }
}

@Composable
internal fun FeedbackDialog(dismiss: () -> Unit, write: (Boolean) -> Unit) {
    // Consent applies only to this screen and this particular report.
    var attach by remember { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = dismiss,
        title = { Text("의견 보내기") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                Text("Firebase에서 오류나 개선 의견을 작성해요. 처음에는 초대받은 Google 계정으로 로그인해 주세요.")
                Row(
                    Modifier.padding(top = 12.dp).fillMaxWidth().heightIn(min = 48.dp)
                        .toggleable(attach, role = Role.Checkbox) { attach = it },
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Checkbox(checked = attach, onCheckedChange = null)
                    Text("현재 화면 첨부", Modifier.padding(start = 12.dp))
                }
            }
        },
        confirmButton = { TextButton(onClick = { write(attach) }) { Text("작성하기") } },
        dismissButton = { TextButton(onClick = dismiss) { Text("취소") } },
    )
}
