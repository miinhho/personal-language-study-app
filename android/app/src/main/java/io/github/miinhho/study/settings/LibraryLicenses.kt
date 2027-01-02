package io.github.miinhho.study.settings

import androidx.annotation.RawRes
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.R
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject

private data class License(val name: String, val text: String, val url: String)
private data class Library(val id: String, val name: String, val version: String, val licenses: List<License>)

private fun readLibraries(json: String): List<Library> {
    val data = JSONObject(json)
    val licenses = data.getJSONObject("licenses")
    val libraries = data.getJSONArray("libraries")
    return List(libraries.length()) { index ->
        val library = libraries.getJSONObject(index)
        val id = library.getString("uniqueId")
        val ids = library.optJSONArray("licenses")
        Library(id, library.optString("name", id), library.optString("artifactVersion"),
            List(ids?.length() ?: 0) {
                val key = requireNotNull(ids).getString(it)
                val item = licenses.optJSONObject(key) ?: JSONObject()
                License(item.optString("name", key), item.optString("content"), item.optString("url"))
            },
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun LibraryLicenses() {
    val resources = LocalContext.current.resources
    val libraries by produceState<List<Library>?>(null, resources) {
        value = withContext(Dispatchers.IO) {
            val json = resources.openRawResource(R.raw.aboutlibraries).bufferedReader().use { it.readText() }
            fun font(name: String, id: String, version: String, @RawRes notice: Int): Library {
                val text = resources.openRawResource(notice).bufferedReader().use { it.readText() }
                val license = License("SIL Open Font License 1.1", text, "https://github.com/google/fonts/tree/main/ofl/$id")
                return Library("google/fonts/ofl/$id", name, version, listOf(license))
            }
            (readLibraries(json) + listOf(
                font("Noto Sans", "notosans", "2.015", R.raw.notosans_ofl),
                font("Noto Sans JP", "notosansjp", "2.004-H2", R.raw.notosans_cjk_ofl),
                font("Noto Sans KR", "notosanskr", "2.004-H2", R.raw.notosans_cjk_ofl),
            )).sortedBy { it.name.lowercase() }
        }
    }
    var selected by rememberSaveable { mutableStateOf<String?>(null) }
    val entries = libraries
    if (entries == null) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        return
    }
    LazyColumn {
        items(entries, key = { it.id }) { library ->
            ListItem(
                modifier = Modifier.clickable { selected = library.id },
                headlineContent = { Text(library.name) },
                supportingContent = { Text(library.id) },
                trailingContent = { Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null) },
            )
        }
    }
    val library = entries.firstOrNull { it.id == selected } ?: return
    ModalBottomSheet(
        onDismissRequest = { selected = null },
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
    ) {
        Column(Modifier.verticalScroll(rememberScrollState()).padding(horizontal = 21.dp, vertical = 16.dp)) {
            Text(library.name, style = MaterialTheme.typography.titleLarge)
            Text("${library.id} · ${library.version}", style = MaterialTheme.typography.bodySmall)
            if (library.licenses.isEmpty()) Text("등록된 라이선스 정보가 없어요.")
            library.licenses.forEach { license ->
                Section(license.name)
                if (license.text.isNotBlank()) {
                    SelectionContainer { Text(license.text, style = MaterialTheme.typography.bodySmall) }
                }
                if (license.url.startsWith("https://")) SourceLink("원문 보기", license.url)
            }
        }
    }
}
