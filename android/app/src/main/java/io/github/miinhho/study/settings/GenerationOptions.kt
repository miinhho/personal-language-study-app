package io.github.miinhho.study.settings

import io.github.miinhho.study.ui.LanguageSelector
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Remove
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.error
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.model.GenerationSettings

@Composable
internal fun GenerationOptions(state: SettingsUiState, language: (String) -> Unit, submit: (String, GenerationSettings) -> Unit) {
    val japanese = state.lang == "ja"
    val name = if (japanese) "일본어" else "영어"
    val plan = if (japanese) state.japanese else state.english
    Row(
        Modifier.fillMaxWidth().padding(top = 20.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Section("$name 학습", Modifier.weight(1f))
        LanguageSelector(state.lang, language, reduceMotion = state.reduceSwitchMotion)
    }
    // A restored plan invalidates a draft. Reading another practice does not.
    key(state.lang, plan.config.daily, plan.config.unreadLimit) {
        GenerationOption(name, plan) { submit(state.lang, it) }
    }
}

@Composable
private fun GenerationOption(name: String, plan: GenerationPlan, save: (GenerationSettings) -> Unit) {
    val (config, unread) = plan
    var editing by rememberSaveable { mutableStateOf(false) }
    val colors = MaterialTheme.colorScheme
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClickLabel = "수정") { editing = true }
            .padding(vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text("하루 목표")
            Text("안 읽은 실습 $unread / ${config.unreadLimit}편", style = MaterialTheme.typography.bodyMedium,
                color = colors.onSurfaceVariant)
        }
        Text(if (config.daily == 0) "일시정지" else "${config.daily}편", color = colors.primary)
        Spacer(Modifier.width(8.dp))
        Icon(Icons.Outlined.Edit, "$name 새 실습 설정", tint = colors.primary, modifier = Modifier.size(20.dp))
    }
    if (editing) GenerationSheet(name, config, save, dismiss = { editing = false })
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun GenerationSheet(
    name: String,
    config: GenerationSettings,
    save: (GenerationSettings) -> Unit,
    dismiss: () -> Unit,
) {
    var daily by rememberSaveable { mutableStateOf(config.daily.toString()) }
    var limit by rememberSaveable { mutableStateOf(config.unreadLimit.toString()) }
    ModalBottomSheet(
        onDismissRequest = dismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = MaterialTheme.colorScheme.surface,
        dragHandle = null,
    ) {
        GenerationForm(name, daily, { daily = it }, limit, { limit = it }, dismiss) {
            save(it)
            dismiss()
        }
    }
}

@Composable
internal fun GenerationForm(
    name: String,
    daily: String,
    setDaily: (String) -> Unit,
    limit: String,
    setLimit: (String) -> Unit,
    dismiss: () -> Unit,
    save: (GenerationSettings) -> Unit,
) {
    val count = daily.toIntOrNull()?.takeIf { it in 0..10 }
    val cap = limit.toIntOrNull()?.takeIf { it in 1..100 }
    val colors = MaterialTheme.colorScheme
    Column(Modifier.padding(horizontal = 22.dp, vertical = 16.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("$name 새 실습", Modifier.weight(1f), style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold)
            IconButton(dismiss) { Icon(Icons.Outlined.Close, "닫기") }
        }
        Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState())) {
            HorizontalDivider(color = colors.outlineVariant)
            Quantity("하루 목표", daily, count, 0..10, ImeAction.Next, setDaily)
            HorizontalDivider(color = colors.outlineVariant)
            Quantity("안 읽은 실습 한도", limit, cap, 1..100, ImeAction.Done, setLimit)
            Text("PC 동기화 후 내일부터 적용돼요.", Modifier.padding(vertical = 16.dp),
                style = MaterialTheme.typography.bodyMedium, color = colors.onSurfaceVariant)
        }
        Button(
            modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp),
            shape = RoundedCornerShape(15.dp),
            enabled = count != null && cap != null,
            onClick = {
                if (count != null && cap != null) save(GenerationSettings(daily = count, unreadLimit = cap))
            },
        ) { Text("저장", fontWeight = FontWeight.Bold) }
    }
}

@Composable
private fun Quantity(
    label: String,
    value: String,
    number: Int?,
    range: IntRange,
    action: ImeAction,
    update: (String) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    val hint = "${range.first}~${range.last}편"
    val buttonColors = IconButtonDefaults.filledIconButtonColors(
        containerColor = colors.surfaceContainer, contentColor = colors.primary,
    )
    Row(Modifier.fillMaxWidth().padding(vertical = 16.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(label)
            Text(hint, style = MaterialTheme.typography.bodyMedium,
                color = if (number == null) colors.error else colors.onSurfaceVariant)
        }
        FilledIconButton(
            onClick = { number?.let { update((it - 1).toString()) } },
            enabled = number != null && number > range.first, colors = buttonColors,
        ) { Icon(Icons.Outlined.Remove, "$label 줄이기") }
        BasicTextField(
            value = value, onValueChange = update, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = action),
            modifier = Modifier.width(58.dp).heightIn(min = 48.dp).semantics {
                contentDescription = label
                if (number == null) error(hint)
            },
            textStyle = MaterialTheme.typography.titleLarge.copy(
                color = if (number == null) colors.error else colors.onSurface,
                textAlign = TextAlign.Center, fontWeight = FontWeight.Bold,
            ),
            cursorBrush = SolidColor(colors.primary),
            decorationBox = { inner -> Box(contentAlignment = Alignment.Center) { inner() } },
        )
        FilledIconButton(
            onClick = { number?.let { update((it + 1).toString()) } },
            enabled = number != null && number < range.last, colors = buttonColors,
        ) { Icon(Icons.Outlined.Add, "$label 늘리기") }
    }
}
