package io.github.miinhho.study.settings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.analytics.Ux
import io.github.miinhho.study.model.GenerationSettings

private const val generationTiming = "내일부터 PC가 동기화 후 처음 세우는 계획에 반영돼요."

@Composable
internal fun GenerationOptions(
    english: GenerationPlan,
    japanese: GenerationPlan,
    submit: (String, GenerationSettings) -> Unit,
) {
    Section("새 실습")
    Text(
        "새 실습이 한도에 가까우면 하루 목표보다 적게 만들어요. $generationTiming",
        style = MaterialTheme.typography.bodyMedium,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
    // A PC restore can replace a plan while the editor is open or off screen.
    // Inventory changes alone must preserve the draft.
    key("en", english.config.daily, english.config.unreadLimit) {
        GenerationOption("en", english) { submit("en", it) }
    }
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    key("ja", japanese.config.daily, japanese.config.unreadLimit) {
        GenerationOption("ja", japanese) { submit("ja", it) }
    }
}

@Composable
private fun GenerationOption(lang: String, plan: GenerationPlan, save: (GenerationSettings) -> Unit) {
    val name = if (lang == "ja") "일본어" else "영어"
    val (config, unread) = plan
    var editing by rememberSaveable { mutableStateOf(false) }
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClickLabel = "수정") { editing = true }
            .padding(vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            val daily = if (config.daily == 0) "생성 일시정지" else "하루 목표 ${config.daily}편"
            Text("$name · $daily", fontWeight = FontWeight.Medium)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                val color = MaterialTheme.colorScheme.onSurfaceVariant
                Text("이 기기의 새 실습 ${unread}편", style = MaterialTheme.typography.bodyMedium, color = color)
                Text("한도 ${config.unreadLimit}편", style = MaterialTheme.typography.bodyMedium, color = color)
            }
        }
        Icon(Icons.Outlined.Edit, "$name 새 실습 설정", tint = MaterialTheme.colorScheme.primary)
    }
    if (editing) GenerationDialog(lang, name, config, save) { editing = false }
}

@Composable
private fun GenerationDialog(
    lang: String,
    name: String,
    config: GenerationSettings,
    save: (GenerationSettings) -> Unit,
    dismiss: () -> Unit,
) {
    var daily by rememberSaveable { mutableStateOf(config.daily.toString()) }
    var limit by rememberSaveable { mutableStateOf(config.unreadLimit.toString()) }
    val count = daily.toIntOrNull()?.takeIf { it in 0..10 }
    val cap = limit.toIntOrNull()?.takeIf { it in 1..100 }
    val unchanged = count == config.daily && cap == config.unreadLimit
    fun cancel() {
        dismiss()
        Ux.emit(
            "generation_submission", "target_lang" to lang, "result" to "cancelled",
            "changed_daily" to (count != config.daily), "changed_limit" to (cap != config.unreadLimit),
        )
    }
    AlertDialog(
        onDismissRequest = ::cancel,
        title = { Text("$name 새 실습") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                OutlinedTextField(
                    value = daily, onValueChange = { daily = it },
                    label = { Text("하루 생성 목표") }, singleLine = true,
                    supportingText = { Text("0~10편 · 0이면 생성 일시정지") },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Next),
                    isError = count == null,
                )
                OutlinedTextField(
                    value = limit, onValueChange = { limit = it },
                    label = { Text("새 실습 한도") }, singleLine = true,
                    supportingText = { Text("1~100편") },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
                    isError = cap == null,
                )
                if (unchanged) Text("PC를 백업에서 복구했다면 이 기기의 설정을 다시 보낼 수 있어요.")
                Text(generationTiming)
            }
        },
        dismissButton = { TextButton(::cancel) { Text("취소") } },
        confirmButton = {
            TextButton(
                enabled = count != null && cap != null,
                onClick = {
                    if (count == null || cap == null) return@TextButton
                    save(config.copy(daily = count, unreadLimit = cap))
                    dismiss()
                },
            ) { Text(if (unchanged) "다시 보내기" else "저장") }
        },
    )
}
