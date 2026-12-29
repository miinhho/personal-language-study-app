package io.github.miinhho.study.practice

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.OutlinedTextField
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Usage
import java.time.Instant
import java.time.ZoneId
import io.github.miinhho.study.ui.HomeFrame
import io.github.miinhho.study.ui.LocalFeedback
import io.github.miinhho.study.ui.StudyTheme
import io.github.miinhho.study.ui.TopBar

private data class SampleCatalog(
    val lang: String = "en",
    val practices: List<Practice> = emptyList(),
    val progress: Map<String, Progress> = emptyMap(),
    val now: Long = 1_798_192_800_000L,
) {
    fun catalog(): PracticeCatalog {
        val zone = ZoneId.systemDefault()
        return PracticeCatalog(practices, progress, Instant.ofEpochMilli(now).atZone(zone).toLocalDate(), zone)
    }
}

private fun practiceSample(lang: String): SampleCatalog {
    val now = 1_798_192_800_000L
    val ja = lang == "ja"
    val keyword = if (ja) "間に合う" else "make it"
    val phrase = if (ja) "まだ間に合うかな。" else "Will we make it?"
    val start = phrase.indexOf(keyword)
    val use = Usage(start, start + keyword.length, keyword, keyword, "in-time", "시간에 맞추다")
    val train = Practice(
        "train", lang, "막차를 놓칠 것 같아", "여행·이동", "역으로 서둘러 가는 길", now - 60_000,
        listOf(
            Line(false, if (ja) "終電は何時？" else "What time is the last train?", "막차는 몇 시야?", emptyList()),
            Line(true, phrase, "아직 시간에 맞을 수 있을까?", listOf(use)),
        ),
    )
    val home = train.copy(
        id = "morning", category = "일상", title = "늦잠을 잔 아침", situation = "집에서 준비하며",
        lines = listOf(Line(false, if (ja) "今起きた！" else "I just woke up!", "지금 일어났어!", emptyList())),
    )
    val coffee = train.copy(
        id = "coffee", category = "카페·식당", title = "커피 한 잔의 여유", situation = "카페에서 주문하기",
        lines = listOf(Line(false, if (ja) "ご注文は？" else "What can I get you?", "무엇을 드릴까요?", emptyList())),
    )
    val airport = train.copy(
        id = "airport", title = "공항 가는 버스", situation = "정류장에서 행선지 확인",
        lines = listOf(Line(false, if (ja) "空港に行きますか？" else "Does this go to the airport?", "공항에 가나요?", emptyList())),
    )
    val ticket = train.copy(id = "ticket", title = "기차표를 예매할 때")
    return SampleCatalog(
        lang = lang, practices = listOf(train, home, coffee, airport, ticket),
        progress = mapOf(
            "ticket" to Progress("ticket", firstAt = now, lastAt = now, savedAt = now, completedAt = now),
            "train" to Progress("train", firstAt = now, lastAt = now),
        ),
        now = now,
    )
}

@Composable
private fun PracticeSample(state: SampleCatalog) {
    StudyTheme(state.lang) {
        HomeFrame(state.lang, false) { PracticeScreen(state.catalog().home(), {}, {}) { _, _ -> } }
    }
}

@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
fun FeedbackHomePreview() {
    CompositionLocalProvider(LocalFeedback provides {}) {
        PracticeSample(practiceSample("ja"))
    }
}

@Preview(name = "일본어 다크", widthDp = 380, heightDp = 724, uiMode = android.content.res.Configuration.UI_MODE_NIGHT_YES)
@Preview(name = "추천 실습", widthDp = 380, heightDp = 724)
@Composable
private fun JapanesePractice() = PracticeSample(practiceSample("ja"))

@Preview(name = "영어 다크", widthDp = 380, heightDp = 724, uiMode = android.content.res.Configuration.UI_MODE_NIGHT_YES)
@Preview(name = "실습 한 개", widthDp = 380, heightDp = 724)
@Composable
private fun EnglishPractice() {
    val sample = practiceSample("en")
    PracticeSample(sample.copy(practices = sample.practices.take(1)))
}

@Preview(name = "상황 11개 · 큰 글씨", widthDp = 340, heightDp = 1460, fontScale = 1.35f)
@Composable
private fun FullPracticeCatalog() {
    val sample = practiceSample("en")
    val categories = listOf(
        "일상", "교통", "여행·숙박", "카페·식당", "친구·관계", "업무",
        "쇼핑", "학교·학습", "건강·진료", "취미·여가", "생활 서비스",
    )
    val items = categories.mapIndexed { i, name ->
        sample.practices.first().copy(
            id = "practice-$i", category = name, title = "친구와 약속한 장소에 조금 늦을 것 같아",
        )
    }
    PracticeSample(sample.copy(practices = items, progress = emptyMap()))
}

@Preview(name = "첫 동기화 전", widthDp = 380, heightDp = 724)
@Composable
private fun WaitingForPractice() = PracticeSample(SampleCatalog())

@Preview(name = "실습 탐색", widthDp = 380, heightDp = 724)
@Composable
private fun BrowsePractice() {
    val selection = BrowseSelection(null, 0)
    val page = practiceSample("ja").catalog().display(selection, emptyList())
    StudyTheme("ja") { BrowseScreen(page, selection, {}, {}, {}, {}, {}, {}) }
}

@Preview(name = "완료한 실습", widthDp = 380, heightDp = 724)
@Preview(name = "완료한 실습 · 큰 글씨", widthDp = 320, heightDp = 724, fontScale = 2f)
@Composable
private fun CompletedPractice() {
    val selection = BrowseSelection("여행·이동", 1)
    val page = practiceSample("en").catalog().display(selection, emptyList())
    StudyTheme("en") { BrowseScreen(page, selection, {}, {}, {}, {}, {}, {}) }
}

@Preview(name = "실습 검색 결과", widthDp = 380, heightDp = 724)
@Composable
private fun PracticeResults() {
    StudyTheme("en") {
        Column {
            TopBar("검색", {})
            OutlinedTextField("공항", {}, Modifier.fillMaxWidth().padding(horizontal = 21.dp))
            val sample = practiceSample("en")
            val airport = sample.practices.first { it.id == "airport" }
            SearchResults(listOf(PracticeMatch(airport, airport.lines.first())), false, sample.progress, { _, _ -> }, {})
        }
    }
}
