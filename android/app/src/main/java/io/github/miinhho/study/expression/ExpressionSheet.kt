package io.github.miinhho.study.expression

import io.github.miinhho.study.ui.forLanguage
import io.github.miinhho.study.ui.baseMeaning
import io.github.miinhho.study.ui.lemmaReading
import androidx.compose.foundation.clickable
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.layout.boundsInWindow
import androidx.compose.ui.layout.onGloballyPositioned
import io.github.miinhho.study.analytics.LocalStudyVisit
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.analytics.KanjiOrigin
import io.github.miinhho.study.analytics.VisitStart
import io.github.miinhho.study.analytics.kanjiExposure
import io.github.miinhho.study.kanji.KanjiRows
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.ui.contextLabel

@Composable
internal fun BoxScope.ExpressionBackdrop(dismiss: () -> Unit) {
    Box(
        Modifier.matchParentSize().background(MaterialTheme.colorScheme.scrim.copy(alpha = 0.18f))
            .pointerInput(dismiss) { detectTapGestures { dismiss() } },
    )
}

@Composable
internal fun ExpressionSheet(
    lang: String,
    line: Int,
    use: Usage,
    wholeLine: Boolean,
    alternatives: List<Source>,
    collectionAction: CollectionAction,
    saving: Boolean,
    modifier: Modifier,
    action: (ExpressionAction) -> Unit,
    source: Source? = null,
    utterance: Line? = null,
) {
    val manual = use.sense.startsWith("manual:")
    var expanded by rememberSaveable(source?.practiceId, line, use.start, use.end) { mutableStateOf(false) }
    val visit = LocalStudyVisit.current
    val choices = if (lang == "ja" && source != null) {
        val origin = when (visit?.start) {
            VisitStart.Practice, VisitStart.Revisit -> KanjiOrigin.Practice
            VisitStart.Grammar, VisitStart.GrammarExample -> KanjiOrigin.Grammar
            else -> null
        }
        kanjiExposure(origin, source)
    } else null
    val exposure = remember(visit, line, use, wholeLine) {
        ExpressionObservation { event -> visit?.emit(event) }
    }
    Surface(
        modifier.fillMaxWidth().onGloballyPositioned {
            if (!it.boundsInWindow().isEmpty) exposure.shown(manual, wholeLine, use.meaning.isBlank())
        },
        color = MaterialTheme.colorScheme.background,
        shadowElevation = 12.dp,
        shape = RoundedCornerShape(topStart = 26.dp, topEnd = 26.dp),
    ) {
        Column(
            Modifier.padding(start = 22.dp, end = 22.dp, top = 11.dp, bottom = 23.dp),
        ) {
            val original = LocalTextStyle.current.forLanguage(lang)
            val scroll = key(use.sense, use.start, use.end) { rememberScrollState() }
            Column(Modifier.weight(1f, fill = false).padding(bottom = 12.dp).verticalScroll(scroll)) {
                Row(verticalAlignment = Alignment.Top) {
                    val canOpen = source != null && utterance != null
                    Row(
                        Modifier.weight(1f).clickable(enabled = canOpen, onClickLabel = "표현 상세") {
                            if (collectionAction == CollectionAction.Open && !saving) action(ExpressionAction.Save)
                            else expanded = true
                        }.padding(vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f)) {
                            val reading = source?.lemmaReading
                            Text(
                                use.lemma, style = original,
                                fontWeight = if (manual) FontWeight.Medium else FontWeight.Bold,
                                fontSize = if (manual) 18.sp else 26.sp,
                                lineHeight = if (manual) 28.sp else 36.sp,
                            )
                            if (!reading.isNullOrBlank() && reading != use.lemma) {
                                Text(reading, style = original, fontSize = 14.sp)
                            }
                            val base = source?.baseMeaning ?: use.baseMeaning
                            val meaning = when {
                                manual -> use.meaning.takeIf { wholeLine }
                                base != null -> base
                                else -> use.contextLabel(null)
                            }
                            if (meaning != null) {
                                Text(
                                    meaning,
                                    Modifier.padding(vertical = 4.dp).onGloballyPositioned {
                                        if (!manual && use.meaning.isNotBlank() && !it.boundsInWindow().isEmpty) exposure.visible()
                                    },
                                    fontSize = 16.sp,
                                )
                            }
                        }
                        if (canOpen) Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null)
                    }
                    IconButton({ action(ExpressionAction.Select(null)) }) { Icon(Icons.Default.Close, "닫기") }
                }
                if (lang == "ja" && source != null) KanjiRows(listOf(source), choices)
                if (alternatives.isNotEmpty()) {
                    Text("겹치는 표현", color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 13.sp)
                    alternatives.forEachIndexed { index, source ->
                        if (index > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        Column(
                            Modifier.fillMaxWidth().clickable(role = Role.Button) { action(ExpressionAction.Select(source)) }
                                .heightIn(min = 48.dp).padding(vertical = 8.dp),
                        ) {
                            Text(source.usage.surface, style = original, fontSize = 16.sp, lineHeight = 23.sp)
                            Text(source.usage.meaning, color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 13.sp)
                        }
                    }
                }
            }
            SaveExpression(use, collectionAction, saving, action)
        }
    }
    if (expanded && source != null && utterance != null) {
        Dialog(
            onDismissRequest = { expanded = false },
            properties = DialogProperties(usePlatformDefaultWidth = false),
        ) {
            Surface(Modifier.fillMaxSize()) {
                ExpressionDetail(
                    lang, use.lemma, source.baseMeaning, listOf(source), mapOf(source to utterance), { expanded = false },
                    choices = choices,
                ) {
                    SaveExpression(use, collectionAction, saving) {
                        expanded = false
                        action(it)
                    }
                }
            }
        }
    }
}

@Composable
private fun SaveExpression(use: Usage, target: CollectionAction, saving: Boolean, action: (ExpressionAction) -> Unit) {
    val enabled = !saving && target != CollectionAction.Checking
    if (target == CollectionAction.Open) {
        OutlinedButton(
            onClick = { action(ExpressionAction.PickFolder) },
            enabled = enabled, modifier = Modifier.fillMaxWidth().heightIn(min = 50.dp),
        ) { Text("저장됨 · 단어장 분류") }
    } else {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Button(
                onClick = { action(ExpressionAction.Save) },
                modifier = Modifier.weight(1f).heightIn(min = 50.dp),
                shape = RoundedCornerShape(15.dp),
                enabled = enabled,
            ) {
                if (target == CollectionAction.Save) {
                    val label = if (use.lemma.length > 16) "표현 저장" else "${use.lemma} 저장"
                    Text(label, maxLines = 2, overflow = TextOverflow.Ellipsis)
                } else Text(target.label)
            }
            if (target != CollectionAction.Retry && target != CollectionAction.Checking) {
                IconButton(onClick = { action(ExpressionAction.PickFolder) }, enabled = enabled) {
                    Icon(Icons.Outlined.Folder, "단어장에 담기")
                }
            }
        }
    }
}
