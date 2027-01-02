package io.github.miinhho.study.arrange

import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.review.ReviewComplete
import io.github.miinhho.study.ui.StudyTheme

@Composable
private fun PreviewArrangement(lang: String, question: Sentence, answer: Boolean = false) {
    StudyTheme(lang) {
        Surface {
            SentenceQuestion(lang, question, 1, 3, if (answer) listOf("1분", "6분", "10분", "4일") else null,
                {}, {}, {}, {}, {})
        }
    }
}

private val luggage = Usage(2, 4, "荷物", "荷物", "bag", "짐")
private val question = Sentence(
    Source("bag", 1, luggage), "짐 맡기기",
    Line(false, "何かお手伝いしましょうか。", "무엇을 도와드릴까요?", emptyList()),
    Line(true, "この荷物を預けてもいいですか。", "이 짐을 맡겨도 될까요?", listOf(luggage)),
    listOf("この", "荷物", "を預けてもいいですか。"),
)

@Preview(widthDp = 360, heightDp = 740)
@Composable
internal fun ArrangeJapanesePreview() = PreviewArrangement("ja", question)

@Preview(widthDp = 360, heightDp = 740)
@Composable
internal fun ArrangeAnswerPreview() = PreviewArrangement("ja", question, true)

@Preview(widthDp = 320, heightDp = 600, fontScale = 1.4f)
@Composable
internal fun ArrangeLongEnglishPreview() {
    val coffee = Usage(20, 31, "iced coffee", "iced coffee", "coffee", "아이스 커피")
    PreviewArrangement("en", Sentence(Source("cafe", 0, coffee), "카페에서 주문하기", null,
        Line(true, "Could I get a large iced coffee with extra milk and no sugar please?",
            "큰 사이즈 아이스 커피에 우유를 조금 더 넣고 설탕은 빼 주시겠어요?", listOf(coffee)),
        listOf("Could I get a large", "iced coffee", "with extra milk and no sugar please?")))
}

@Preview(widthDp = 360, heightDp = 740)
@Composable
internal fun ArrangeEmptyPreview() {
    StudyTheme("ja") { Surface { ReviewComplete(0, true) {} } }
}
