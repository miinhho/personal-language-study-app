package io.github.miinhho.study.ui

import android.content.Context
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import androidx.core.content.edit

internal class FeedbackActions(
    val shake: Boolean,
    val setShake: (Boolean) -> Unit,
    val open: () -> Unit,
)

internal val LocalFeedback = compositionLocalOf<FeedbackActions?> { null }

@Composable
internal fun FeedbackHost(start: ((Boolean) -> Unit)?, content: @Composable () -> Unit) {
    if (start == null) {
        content()
        return
    }

    val context = LocalContext.current
    val prefs = remember(context) { context.getSharedPreferences("feedback", Context.MODE_PRIVATE) }
    var shake by remember(prefs) { mutableStateOf(prefs.getBoolean("shake", false)) }
    var open by remember { mutableStateOf(false) }
    val actions = remember(shake, prefs) {
        FeedbackActions(shake, setShake = {
            shake = it
            prefs.edit { putBoolean("shake", it) }
        }, open = { open = true })
    }
    CompositionLocalProvider(LocalFeedback provides actions, content = content)
    if (shake) ShakeListener(actions.open)
    if (open) {
        FeedbackSheet({ open = false }) { attach ->
            if (open) {
                open = false
                start(attach)
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun FeedbackSheet(dismiss: () -> Unit, write: (Boolean) -> Unit) {
    ModalBottomSheet(
        onDismissRequest = dismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
    ) {
        FeedbackForm(dismiss, write)
    }
}

@Composable
internal fun FeedbackForm(dismiss: () -> Unit, write: (Boolean) -> Unit) {
    // Consent applies only to this screen and this particular report.
    var attach by remember { mutableStateOf(false) }
    Column(
        Modifier.verticalScroll(rememberScrollState()).padding(start = 21.dp, end = 21.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("피드백", Modifier.weight(1f), style = MaterialTheme.typography.titleLarge)
            IconButton(dismiss) { Icon(Icons.Default.Close, "닫기") }
        }
        Surface(
            shape = RoundedCornerShape(16.dp),
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
        ) {
            Row(
                Modifier.fillMaxWidth().heightIn(min = 60.dp)
                    .toggleable(attach, role = Role.Checkbox) { attach = it }
                    .padding(horizontal = 18.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Checkbox(checked = attach, onCheckedChange = null)
                Text("현재 화면 첨부", Modifier.padding(start = 12.dp))
            }
        }
        Button({ write(attach) }, Modifier.fillMaxWidth().heightIn(min = 52.dp)) {
            Text("작성하기")
        }
    }
}
