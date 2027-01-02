package io.github.miinhho.study.review

import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.ReviewScheduler
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.rubyFor
import io.github.miinhho.study.ui.StudyTheme

@Preview(name = "복습 · 앞면", widthDp = 380, heightDp = 724)
@Composable
internal fun ReviewFront() = PreviewReview("en", false)

@Preview(name = "복습 · 읽는 법", widthDp = 380, heightDp = 724)
@Composable
internal fun JapaneseReviewFront() = PreviewReview("ja", false)

@Preview(name = "복습 · 정답", widthDp = 380, heightDp = 724)
@Composable
internal fun JapaneseReviewAnswer() = PreviewReview("ja", true)

@Preview(name = "복습 · 일본어 구절", widthDp = 320, heightDp = 724, fontScale = 1.4f)
@Composable
internal fun JapanesePhraseAnswer() {
    val usage = Usage(3, 12, "荷物を預けてもいい", "荷物を預けてもいい", "permission", "짐을 맡겨도 되다")
    val line = Line(
        true, "今から荷物を預けてもいいですか？", "지금부터 짐을 맡겨도 될까요?", listOf(usage),
        "いまからにもつをあずけてもいいですか？",
        ruby = listOf(Ruby(0, 1, "いま"), Ruby(3, 5, "にもつ"), Ruby(6, 7, "あず")),
    )
    val word = Word(
        "luggage", "ja", usage.lemma, usage.sense, usage.meaning, 1L, "2026-12-25",
        listOf(Source("hotel", 0, usage)),
    )
    val answer = ReviewAnswer(line, null, intervals(word, previewNow))
    StudyTheme("ja", dark = true) {
        ReviewCard(
            ReviewUiState.Card(word, 1, 4, line.rubyFor(usage), answer),
            back = {}, reveal = {}, open = { _, _ -> }, grade = {},
        )
    }
}

@Preview(name = "복습 · 복합어 일부", widthDp = 360, heightDp = 720)
@Composable
internal fun JapaneseCompoundAnswer() {
    val usage = Usage(5, 7, "発表", "発表", "presentation", "발표")
    val line = Line(
        false, "今度の研究発表、誰がするの？", "이번 연구 발표는 누가 해?", listOf(usage),
        "こんどのけんきゅうはっぴょう、だれがするの？",
    )
    val word = Word(
        "talk", "ja", usage.lemma, usage.sense, usage.meaning, 1L, "2026-12-25",
        listOf(Source("seminar", 0, usage)),
    )
    StudyTheme("ja") {
        ReviewCard(
            ReviewUiState.Card(word, 0, 2, line.rubyFor(usage), ReviewAnswer(line, null, intervals(word, previewNow))),
            back = {}, reveal = {}, open = { _, _ -> }, grade = {},
        )
    }
}

@Preview(name = "복습 · 큰 글자", widthDp = 320, heightDp = 600, fontScale = 1.4f)
@Composable
private fun ReviewLargeText() = PreviewReview("en", true)

@Preview(name = "복습 · 완료", widthDp = 380, heightDp = 724)
@Composable
private fun ReviewDone() {
    StudyTheme("ja") { ReviewComplete(4, true) {} }
}

@Preview(name = "복습 · 대기 없음", widthDp = 380, heightDp = 724)
@Composable
internal fun ReviewEmpty() {
    StudyTheme("en") { ReviewComplete(0, true) {} }
}

private const val previewNow = 864000001L

@Preview(name = "학습 · 다시", widthDp = 360, heightDp = 680)
@Composable
internal fun LearningFront() = PreviewReview("ja", false, ReviewScheduler.grade(Memory("word"), 1, previewNow))

@Preview(name = "재학습 · 정답", widthDp = 360, heightDp = 680)
@Composable
internal fun RelearningAnswer() {
    val review = ReviewScheduler.grade(Memory("word"), 4, 1L)
    PreviewReview("en", true, ReviewScheduler.grade(review, 1, previewNow))
}

@Composable
private fun PreviewReview(lang: String, revealed: Boolean, memory: Memory? = null) {
    val ja = lang == "ja"
    val usage = if (ja) {
        Usage(0, 3, "急いで", "急ぐ", "hurry", "서두르다")
    } else {
        Usage(13, 20, "make it", "make it", "arrive", "시간 안에 도착하다")
    }
    val line = if (ja) {
        Line(true, "急いで駅に向かってるよ。", "서둘러 역으로 가고 있어.", listOf(usage), "いそいでえきにむかってるよ。",
            ruby = listOf(Ruby(0, 1, "いそ"), Ruby(3, 4, "えき"), Ruby(5, 6, "む")))
    } else {
        Line(true, "Can we still make it by six?", "우리 여섯 시까지 갈 수 있을까?", listOf(usage))
    }
    val practice = Practice("train", lang, "약속 시간", "여행·이동", "역에서", 1L, listOf(line))
    val word = Word(
        "word", lang, usage.lemma, usage.sense, usage.meaning, 1L, "2026-12-25",
        listOf(Source(practice.id, 0, usage)), memory,
    )
    val reply = if (ja) {
        Line(true, "急いで準備するね。", "서둘러 준비할게.", listOf(usage))
    } else {
        Line(true, "I can make it by noon.", "정오까지 갈 수 있어.", listOf(usage.copy(start = 6, end = 13)))
    }
    val other = practice.copy(id = "lunch", title = "점심 약속", lines = listOf(reply))
    val answer = if (revealed) {
        ReviewAnswer(line, Source(other.id, 0, reply.uses.single()), intervals(word, previewNow))
    } else null
    StudyTheme(lang) {
        ReviewCard(
            ReviewUiState.Card(word, 1, if (memory == null) 4 else 2, line.rubyFor(usage), answer),
            back = {}, reveal = {}, open = { _, _ -> }, grade = {},
        )
    }
}
