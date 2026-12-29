package io.github.miinhho.study.settings

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Composable
internal fun SyncOptions(status: String, setupUid: String?, canConnect: Boolean, connect: () -> Unit) {
    Section("자료와 학습 기록")
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(
            status.replace(" · ", "\n"), Modifier.weight(1f), fontSize = 13.sp, lineHeight = 20.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        TextButton(connect, enabled = canConnect) { Text("동기화") }
    }
    if (setupUid != null) {
        Text("동기화하려면 아래 UID를 소유자로 등록하세요.", fontSize = 14.sp)
        SelectionContainer {
            Text(setupUid, Modifier.padding(vertical = 8.dp), color = MaterialTheme.colorScheme.primary)
        }
    }
}

@Composable
internal fun DictionarySources() {
    Section("어휘 자료 출처")
    Text("사전의 뜻을 바탕으로 문맥에 맞게 풀이했어요.", style = MaterialTheme.typography.bodyMedium)
    SourceLink("Open English WordNet Community", "https://en-word.net/")
    SourceLink("CC BY 4.0", "https://creativecommons.org/licenses/by/4.0/")
    SourceLink("JMdict", "https://www.edrdg.org/jmdict/j_jmdict.html")
    Text("© James William Breen & Electronic Dictionary Research and Development Group", fontSize = 13.sp)
    SourceLink("EDRDG 이용 조건 · CC BY-SA 4.0", "https://www.edrdg.org/edrdg/licence.html")
}

@Composable
private fun SourceLink(label: String, url: String) {
    val links = LocalUriHandler.current
    var unavailable by rememberSaveable(url) { mutableStateOf(false) }
    TextButton(onClick = {
        unavailable = try {
            links.openUri(url)
            false
        } catch (_: IllegalArgumentException) {
            true
        }
    }) { Text(label) }
    if (unavailable) {
        Text("링크를 열 수 없어요. 아래 주소를 복사해 주세요.", style = MaterialTheme.typography.bodyMedium)
        SelectionContainer { Text(url, style = MaterialTheme.typography.bodyMedium) }
    }
}
