package io.github.miinhho.study.search

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.ui.TopBar

@Composable
internal fun SearchScreen(
    books: Boolean,
    back: () -> Unit,
    content: @Composable (query: State<String>) -> Unit,
) {
    val query = rememberSaveable(books) { mutableStateOf("") }
    Column(Modifier.fillMaxSize()) {
        TopBar("검색", back)
        SearchField(query, books) { query.value = it }
        content(query)
    }
}

@Composable
private fun SearchField(input: State<String>, books: Boolean, change: (String) -> Unit) {
    val query = input.value
    val focus = LocalFocusManager.current
    val colors = MaterialTheme.colorScheme
    OutlinedTextField(
        value = query, onValueChange = change,
        modifier = Modifier.fillMaxWidth().padding(horizontal = 21.dp, vertical = 10.dp),
        singleLine = true, shape = MaterialTheme.shapes.large,
        leadingIcon = { Icon(Icons.Outlined.Search, null) },
        trailingIcon = if (query.isEmpty()) null else {
            { IconButton({ change("") }) { Icon(Icons.Outlined.Close, "검색어 지우기") } }
        },
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        keyboardActions = KeyboardActions(onSearch = { focus.clearFocus() }),
        colors = OutlinedTextFieldDefaults.colors(
            unfocusedContainerColor = colors.surfaceContainer,
            unfocusedBorderColor = colors.surfaceContainer,
            focusedContainerColor = colors.surfaceContainerLowest,
        ),
        placeholder = { Text(if (books) "표현, 예문, 단어장" else "제목, 원문, 번역, 표현") },
    )
}
