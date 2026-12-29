package io.github.miinhho.study.books

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.dp

@Composable
internal fun NewFolderDialog(existingNames: List<String>, dismiss: () -> Unit, create: (String) -> Unit) {
    var input by rememberSaveable { mutableStateOf("") }
    val name = input.trim()
    val duplicate = name in existingNames
    AlertDialog(
        onDismissRequest = dismiss,
        title = { Text("새 단어장") },
        text = {
            OutlinedTextField(
                value = input,
                onValueChange = { if (it.length <= 30) input = it },
                label = { Text("단어장 이름") },
                isError = duplicate,
                supportingText = { if (duplicate) Text("이미 사용 중인 이름이에요.") },
                singleLine = true,
            )
        },
        dismissButton = { TextButton(onClick = dismiss) { Text("취소") } },
        confirmButton = {
            TextButton(onClick = { create(name) }, enabled = name.isNotEmpty() && !duplicate) {
                Text("만들기")
            }
        },
    )
}

@Composable
internal fun AddBookAction(label: String, click: () -> Unit) {
    BookAction(Icons.Default.Add, label, click)
}

@Composable
internal fun BookAction(icon: ImageVector, label: String, click: () -> Unit) {
    TextButton(
        onClick = click,
        shape = RoundedCornerShape(12.dp),
        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp),
    ) {
        Icon(icon, null, Modifier.size(18.dp))
        Spacer(Modifier.width(6.dp))
        Text(label)
    }
}

@Composable
internal fun FinishSelection(done: () -> Unit) {
    Button(
        onClick = done, shape = RoundedCornerShape(16.dp),
        modifier = Modifier.fillMaxWidth().padding(vertical = 14.dp).heightIn(min = 49.dp),
    ) {
        Text("완료")
    }
}
