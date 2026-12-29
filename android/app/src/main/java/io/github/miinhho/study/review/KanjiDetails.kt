package io.github.miinhho.study.review

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import java.io.InputStream
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

internal fun kanjiMeanings(text: String, dictionary: InputStream): Map<String, String?> {
    val meanings = linkedMapOf<String, String?>()
    text.codePoints().forEach {
        if (Character.UnicodeScript.of(it) == Character.UnicodeScript.HAN) {
            meanings[String(Character.toChars(it))] = null
        }
    }
    dictionary.bufferedReader().useLines { rows ->
        for (row in rows) {
            val glyph = row.substringBefore('\t')
            if (glyph in meanings) meanings[glyph] = row.substringAfter('\t')
        }
    }
    return meanings
}

@Composable
internal fun KanjiDetails(text: String, dismiss: () -> Unit) {
    val assets = LocalContext.current.assets
    var notices by remember(text) { mutableStateOf(false) }
    val entries by produceState<Map<String, String?>?>(null, text) {
        value = withContext(Dispatchers.IO) { kanjiMeanings(text, assets.open("kanji.tsv")) }
    }
    if (notices) {
        val license by produceState("") {
            value = withContext(Dispatchers.IO) { assets.open("kanji-notices.txt").bufferedReader().use { it.readText() } }
        }
        AlertDialog(
            onDismissRequest = { notices = false },
            title = { Text("한자 자료 출처") },
            text = { Text(license, Modifier.verticalScroll(rememberScrollState())) },
            confirmButton = { TextButton({ notices = false }) { Text("닫기") } },
        )
        return
    }
    AlertDialog(
        onDismissRequest = dismiss,
        title = { Text("한자 뜻") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                Text("한국 한자 훈음", style = MaterialTheme.typography.labelLarge)
                entries?.forEach { (glyph, meaning) ->
                    Text(glyph, Modifier.padding(top = 14.dp), style = MaterialTheme.typography.headlineSmall)
                    Text(meaning ?: "등록된 뜻이 없어요.", style = MaterialTheme.typography.bodyLarge)
                }
            }
        },
        dismissButton = { TextButton({ notices = true }) { Text("자료 출처") } },
        confirmButton = { TextButton(dismiss) { Text("닫기") } },
    )
}
