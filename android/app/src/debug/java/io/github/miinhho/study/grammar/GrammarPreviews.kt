package io.github.miinhho.study.grammar

import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.ui.StudyTheme

@Preview(widthDp = 360, heightDp = 720)
@Composable
internal fun GrammarContentsPreview() {
    StudyTheme("ja") { Contents(Settings(), lessons, {}) }
}

@Preview(widthDp = 360, heightDp = 720)
@Composable
internal fun GrammarReaderPreview() {
    val index = lessons.indexOfFirst { it.lesson.id == "grammar_permission_v1" }
    StudyTheme("ja") {
        Reader(lessons[index], lessons[index + 1], null, Settings(), null, {}, {}, {}, {})
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
internal fun GrammarLongPreview() {
    StudyTheme("ja", dark = true) {
        Reader(lessons.last(), null, null, Settings(), null, {}, {}, {}, {})
    }
}
