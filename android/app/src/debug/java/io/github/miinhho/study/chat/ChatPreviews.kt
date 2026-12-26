package io.github.miinhho.study.chat

import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.ui.StudyTheme

private val train = Practice(
    "train", "en", "막차를 탈 수 있을까?", "여행·이동", "친구와 역으로 가는 길", 1,
    listOf(
        Line(
            false, "Can we make it in time?", "우리 제시간에 도착할 수 있을까?",
            listOf(Usage(7, 14, "make it", "make it", "arrive", "시간에 맞춰 도착하다")),
        ),
        Line(true, "If we hurry, we can.", "서두르면 갈 수 있어.", emptyList()),
        Line(false, "Which platform is it?", "몇 번 승강장이야?", emptyList()),
        Line(true, "It's platform three.", "3번 승강장이야.", emptyList()),
    ),
)

private val station = train.copy(
    lang = "ja",
    lines = listOf(
        Line(
            false, "急いで！もうすぐ出るよ。", "서둘러! 곧 출발해.",
            listOf(Usage(0, 3, "急いで", "急ぐ", "hurry", "서두르다")), "いそいで！もうすぐでるよ。",
        ),
        Line(true, "間に合うかな？", "시간에 맞출 수 있을까?", emptyList(), "まにあうかな？"),
        Line(false, "大丈夫だよ。", "괜찮아.", emptyList(), "だいじょうぶだよ。"),
    ),
)

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun ChatListeningPreview() {
    StudyTheme("en") {
        ChatContent(train, Settings(), false, Playback(line = 1, offset = 5, playing = true)) {}
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun ChatSelectionPreview() {
    StudyTheme("ja") {
        ChatContent(station, Settings(), false, Playback(), station.tapSource(0, 1)) {}
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun ChatChunkSelectionPreview() {
    val sample = train.copy(
        lines = train.lines.toMutableList().apply {
            this[0] = this[0].copy(
                uses = listOf(Usage(18, 22, "time", "time", "time", "시간")),
                chunks = listOf(Usage(15, 22, "in time", "in time", "chunk:train:0:15:22", "제시간에")),
            )
        },
    )
    StudyTheme("en") {
        ChatContent(sample, Settings(), false, Playback(), sample.rangeSource(0, 15, 22)) {}
    }
}

@Preview(widthDp = 320, heightDp = 620, fontScale = 1.3f)
@Composable
fun ChatMaskedPreview() {
    StudyTheme("ja") {
        ChatContent(station, Settings(mask = true), true, Playback(repeating = true)) {}
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun ChatCollectedPreview() {
    StudyTheme("en") {
        ChatContent(train, Settings(), false, Playback(), train.tapSource(0, 9), collected = true) {}
    }
}
