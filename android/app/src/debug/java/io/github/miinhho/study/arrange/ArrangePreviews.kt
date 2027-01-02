package io.github.miinhho.study.arrange

import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.ui.StudyTheme

@Composable
private fun PreviewArrangement(lang: String, vararg sentences: Sentence) {
    StudyTheme(lang) { Surface { ArrangeScreen(lang, "카페에서 주문하기", sentences.toList(), {}, {}) } }
}

@Preview(widthDp = 360, heightDp = 740)
@Composable
internal fun ArrangeJapanesePreview() {
    PreviewArrangement("ja", Sentence(0, Line(true, "ここで飲みたいです。", "여기서 마시고 싶어요.", emptyList()),
        listOf("ここ", "で", "飲み", "たいです")))
}

@Preview(widthDp = 320, heightDp = 600)
@Composable
internal fun ArrangeLongEnglishPreview() {
    val pieces = "Could I get a large iced coffee with a little extra milk and no sugar please".split(" ")
    PreviewArrangement("en", Sentence(0, Line(true, pieces.joinToString(" ") + "?",
        "큰 사이즈 아이스 커피에 우유를 조금 더 넣고 설탕은 빼 주시겠어요?", emptyList()), pieces))
}

@Preview(widthDp = 360, heightDp = 740)
@Composable
internal fun ArrangeEmptyPreview() {
    PreviewArrangement("ja")
}
