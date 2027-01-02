package io.github.miinhho.study.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.miinhho.study.data.WordLabel
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.Source

internal fun Word.label(source: Source? = original) =
    WordLabel(id, lang, lemma, sense, meaning, day, collectedAt, source?.usage, lemmaMeaning, study = source?.study)

@Composable
internal fun NextArrow() {
    Icon(
        Icons.AutoMirrored.Filled.KeyboardArrowRight, null,
        Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Composable
internal fun WordRow(
    word: WordLabel,
    checked: Boolean? = null,
    showContext: Boolean = false,
    click: () -> Unit,
) {
    val usage = word.original
    val manual = word.sense.startsWith("manual:") || usage?.sense?.startsWith("manual:") == true
    val base = word.study?.baseMeaning?.ifBlank { null } ?: word.baseMeaning
    val raw = base.isNullOrBlank() && usage != null && !showContext
    val title = if (raw) usage.surface else word.lemma
    val reading = if (raw) word.study?.reading else word.study?.lemmaReading
    val meaning = if (manual) null else if (raw) usage.meaning else base
    BookRow(checked, click) {
        val style = LocalTextStyle.current.forLanguage(word.lang)
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 18.sp, lineHeight = 26.sp, fontWeight = FontWeight.Bold, style = style)
            if (!reading.isNullOrBlank() && reading != title) {
                Text(reading, fontSize = 14.sp, lineHeight = 21.sp, style = style,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (showContext) usage?.contextLabel(base)?.let {
                Text(it, fontSize = 13.sp, lineHeight = 19.sp, style = style,
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        if (!meaning.isNullOrBlank()) {
            Text(meaning, Modifier.weight(0.85f), textAlign = TextAlign.End,
                fontSize = 15.sp, lineHeight = 23.sp)
        }
    }
}

@Composable
internal fun BookRow(
    checked: Boolean?,
    click: () -> Unit,
    leading: @Composable () -> Unit = {},
    content: @Composable RowScope.() -> Unit,
) {
    val action = if (checked == null) Modifier.clickable(onClick = click)
    else Modifier.toggleable(value = checked, role = Role.Checkbox, onValueChange = { click() })
    Row(
        Modifier.fillMaxWidth().then(action).padding(vertical = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(13.dp),
    ) {
        leading()
        content()
        if (checked == null) NextArrow()
        else Icon(
            if (checked) Icons.Default.Check else Icons.Default.Add, null,
            tint = MaterialTheme.colorScheme.primary,
        )
    }
}
