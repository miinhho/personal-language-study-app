package io.github.miinhho.study.chat

import io.github.miinhho.study.expression.rangeSource
import io.github.miinhho.study.expression.tapSource
import io.github.miinhho.study.expression.wholeLine
import io.github.miinhho.study.expression.CollectionAction
import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Ruby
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
            ruby = listOf(Ruby(0, 1, "いそ"), Ruby(8, 9, "で")),
        ),
        Line(true, "間に合うかな？", "시간에 맞출 수 있을까?", emptyList(), "まにあうかな？",
            ruby = listOf(Ruby(0, 1, "ま"), Ruby(2, 3, "あ"))),
        Line(false, "大丈夫だよ。", "괜찮아.", emptyList(), "だいじょうぶだよ。",
            ruby = listOf(Ruby(0, 3, "だいじょうぶ"))),
    ),
)

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun ChatListeningPreview() {
    StudyTheme("en") {
        ChatContent(train, Settings(), false, rememberUpdatedState(Playback(line = 1, offset = 5, playing = true))) {}
    }
}

@Preview(name = "실습 완료 전", widthDp = 380, heightDp = 724)
@Composable
fun ChatFinishPreview() {
    StudyTheme("en") {
        ChatContent(train.copy(lines = train.lines.take(2)), Settings(), false, rememberUpdatedState(Playback())) {}
    }
}

@Preview(name = "저장하고 완료한 실습", widthDp = 320, heightDp = 760, fontScale = 1.3f)
@Composable
fun ChatCompletedPreview() {
    StudyTheme("ja") {
        ChatContent(
            station.copy(lines = station.lines.takeLast(2)), Settings(), true,
            rememberUpdatedState(Playback(line = 1, offset = station.lines.last().text.length)), completed = true,
        ) {}
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun ChatSelectionPreview() {
    StudyTheme("ja") {
        ChatContent(station, Settings(), false, rememberUpdatedState(Playback()), station.tapSource(0, 1)) {}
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
        ChatContent(sample, Settings(), false, rememberUpdatedState(Playback()), sample.rangeSource(0, 15, 22)) {}
    }
}

@Preview(widthDp = 320, heightDp = 620, fontScale = 1.3f)
@Composable
fun ChatMaskedPreview() {
    StudyTheme("ja") {
        ChatContent(station, Settings(mask = true), true, rememberUpdatedState(Playback(repeating = true))) {}
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Composable
fun ChatCollectedPreview() {
    StudyTheme("en") {
        ChatContent(train, Settings(), false, rememberUpdatedState(Playback()), train.tapSource(0, 9), CollectionAction.Open) {}
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun WholeLinePreview() {
    val request = Line(
        false,
        "If you're still near the entrance, could you wait by the ticket machines? " +
            "I left my umbrella on the train and the station staff are checking whether anyone turned it in.",
        "아직 입구 근처라면 발매기 옆에서 기다려 줄래? 기차에 우산을 두고 내려서 역무원이 확인 중이야.",
        emptyList(),
    )
    val practice = train.copy(lines = listOf(request, train.lines[1].copy(text = "Sure.", translation = "그래.")))
    StudyTheme("en") {
        ChatContent(practice, Settings(), false, rememberUpdatedState(Playback()), practice.wholeLine(0)) {}
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun JapaneseReadingPreview() {
    val reply = Line(
        true,
        "今から走っても間に合わないと思う。次の電車に乗って、駅に着いたら連絡しようか。",
        "지금부터 뛰어도 늦을 것 같아. 다음 전철을 타고 역에 도착하면 연락할까?",
        emptyList(),
        "いまからはしってもまにあわないとおもう。つぎのでんしゃにのって、えきについたられんらくしようか。",
    )
    StudyTheme("ja") {
        ChatContent(station.copy(lines = listOf(station.lines.first(), reply)), Settings(), false, rememberUpdatedState(Playback(line = 1))) {}
    }
}

@Preview(name = "저장 상태 재확인", widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun CollectionRetryPreview() {
    StudyTheme("ja") {
        ChatContent(
            station, Settings(), false, rememberUpdatedState(Playback()),
            station.tapSource(0, 1), CollectionAction.Retry,
        ) {}
    }
}
