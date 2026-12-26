package io.github.miinhho.study.practice

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.ui.StudyTheme

@Preview(name = "상황별 표지 · 생활", widthDp = 664, heightDp = 696)
@Composable
private fun EverydayCovers() = Covers(
    "여행·이동" to "막차 시간 확인",
    "여행·이동" to "공항 가는 버스",
    "여행·이동" to "호텔에 짐 맡기기",
    "일상" to "늦잠을 잔 아침",
    "카페·식당" to "커피 한 잔의 여유",
    "카페·식당" to "저녁 예약 변경",
)

@Preview(name = "상황별 표지 · 새 분류", widthDp = 664, heightDp = 696)
@Composable
private fun CommunityCovers() = Covers(
    "업무" to "회의 시간 변경",
    "친구·관계" to "주말에 만날까?",
    "쇼핑" to "재킷 교환하기",
    "평생 교육" to "도서관 이용 방법",
    "건강 관리" to "병원 진료 예약",
    "처음 만난 이웃" to "먼저 말 걸기",
)

@Composable
private fun Covers(vararg examples: Pair<String, String>) {
    Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        for (pair in examples.toList().chunked(2)) {
            Row(Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                pair.forEachIndexed { index, (category, title) ->
                    val lang = if (index == 0) "en" else "ja"
                    val example = Line(false, if (index == 0) "Hello!" else "こんにちは。", "안녕하세요.", emptyList())
                    val practice = Practice(title, lang, title, category, title, 1, listOf(example))
                    Column(Modifier.weight(1f)) {
                        StudyTheme(lang) { Cover(practice, Suggestion(0, "", example, null)) {} }
                    }
                }
            }
        }
    }
}
