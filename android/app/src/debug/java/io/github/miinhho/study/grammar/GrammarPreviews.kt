package io.github.miinhho.study.grammar

import io.github.miinhho.study.textbook.Entry
import io.github.miinhho.study.textbook.Lesson
import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.ui.StudyTheme
import io.github.miinhho.study.ui.HomeFrame
import io.github.miinhho.study.ui.StudyTab

// Layoutlib does not expose the APK's Java resources to the preview class loader.
private fun sampleEntry(
    number: Int,
    title: String,
    goal: String,
    form: String = "",
    description: String = "",
    emphasis: List<String> = emptyList(),
    lines: List<Line> = emptyList(),
    chapter: String = "동사의 활용",
): Entry {
    val practice = Practice("preview_$title", "ja", title, "문법", goal, 1, lines)
    return Entry(chapter, number, Lesson(title, goal, form, description, emphasis, practice))
}

private val permission = sampleEntry(
    3, "〜てもいいですか", "해도 될까요?", "て형 + もいいですか",
    "내가 어떤 행동을 해도 괜찮은지 상대에게 허락을 구해요. 상대에게 그 행동을 부탁하는 てください와 행동의 주체가 달라요.",
    listOf("てもいいですか", "てもいいですか"),
    listOf(
        Line(false, "窓を開けてもいいですか？", "창문을 열어도 될까요?", emptyList(),
            ruby = listOf(Ruby(0, 1, "まど"), Ruby(2, 3, "あ"))),
        Line(true, "写真を撮ってもいいですか？", "사진을 찍어도 될까요?", emptyList(),
            ruby = listOf(Ruby(0, 2, "しゃしん"), Ruby(3, 4, "と"))),
    ),
)

private val ongoing = sampleEntry(4, "〜ています", "진행과 결과")

@Preview(widthDp = 360, heightDp = 720)
@Composable
internal fun GrammarContentsPreview() {
    val entries = listOf(
        sampleEntry(1, "〜たいです", "하고 싶어요"),
        sampleEntry(2, "〜てください", "해 주세요"),
        permission, ongoing,
        sampleEntry(5, "〜なくてはいけません", "해야 해요"),
        sampleEntry(1, "〜前に・〜後で", "앞뒤 순서 정하기", chapter = "시간과 경험"),
    )
    StudyTheme("ja") {
        HomeFrame("ja", StudyTab.GRAMMAR) { Contents(Settings(grammarLast = permission.lesson.id), entries, {}) }
    }
}

@Preview(widthDp = 360, heightDp = 720)
@Composable
internal fun GrammarReaderPreview() {
    StudyTheme("ja") {
        Reader(permission, sampleEntry(2, "〜てください", "해 주세요"), ongoing, null, Settings(), null, {}, {}, {})
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
internal fun GrammarLongPreview() {
    val opinion = sampleEntry(
        4, "〜と思います", "의견과 예상", "동사・い형용사 보통형 + と思います\n명사・な형용사 어간 + だと思います",
        "자기 생각을 と 앞에 놓아요. 친구에게 말하듯 보통형으로 바꿔요. 晴れます는 晴れる로, 高いです는 高い로 바꿔요. " +
            "동사의 사전형, ない형, た형도 보통형이에요. 명사나 な형용사의 현재 긍정에는 だ를 붙여요.",
        listOf("と思います", "だと思います"),
        listOf(
            Line(false, "明日は晴れると思います。", "내일은 맑을 것 같아요.", emptyList(),
                ruby = listOf(Ruby(0, 2, "あした"), Ruby(3, 4, "は"), Ruby(7, 8, "おも"))),
            Line(true, "この方法が便利だと思います。", "이 방법이 편리하다고 생각해요.", emptyList(),
                ruby = listOf(Ruby(2, 4, "ほうほう"), Ruby(5, 7, "べんり"), Ruby(9, 10, "おも"))),
        ),
        chapter = "문장 확장하기",
    )
    StudyTheme("ja", dark = true) {
        Reader(opinion, ongoing, null, null, Settings(), null, {}, {}, {})
    }
}
