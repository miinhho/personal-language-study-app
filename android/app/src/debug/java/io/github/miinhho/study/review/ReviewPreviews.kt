package io.github.miinhho.study.review

import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.ui.StudyTheme

@Preview(name = "복습 · 앞면", widthDp = 380, heightDp = 724)
@Composable
private fun ReviewFront() = PreviewReview("en", false)

@Preview(name = "복습 · 정답", widthDp = 380, heightDp = 724)
@Composable
private fun ReviewAnswer() = PreviewReview("ja", true)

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
private fun ReviewEmpty() {
    StudyTheme("en") { ReviewComplete(0, true) {} }
}

@Composable
private fun PreviewReview(lang: String, revealed: Boolean) {
    val ja = lang == "ja"
    val usage = if (ja) {
        Usage(0, 3, "急いで", "急ぐ", "hurry", "서두르다")
    } else {
        Usage(13, 20, "make it", "make it", "arrive", "시간 안에 도착하다")
    }
    val line = if (ja) {
        Line(true, "急いで駅に向かってるよ。", "서둘러 역으로 가고 있어.", listOf(usage))
    } else {
        Line(true, "Can we still make it by six?", "우리 여섯 시까지 갈 수 있을까?", listOf(usage))
    }
    val practice = Practice("train", lang, "약속 시간", "여행·이동", "역에서", 1L, listOf(line))
    val word = Word(
        "word", lang, usage.lemma, usage.sense, usage.meaning, 1L, "2026-12-25",
        listOf(Source(practice.id, 0, usage)),
    )
    val reply = if (ja) {
        Line(true, "急いで準備するね。", "서둘러 준비할게.", listOf(usage))
    } else {
        Line(true, "I can make it by noon.", "정오까지 갈 수 있어.", listOf(usage.copy(start = 6, end = 13)))
    }
    val other = practice.copy(id = "lunch", title = "점심 약속", lines = listOf(reply))
    StudyTheme(lang) {
        ReviewCard(
            StudyState(
                lang,
                practices = listOf(practice, other),
                progress = mapOf(other.id to Progress(other.id, firstAt = 2L, lastAt = 2L)),
            ),
            word, 1, 4, revealed,
            back = {}, reveal = {}, open = { _, _ -> }, grade = {},
        )
    }
}
