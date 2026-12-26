package io.github.miinhho.study.practice

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.ui.StudyTheme

private val everyday = listOf(
    "일상" to "늦잠을 잔 아침",
    "교통" to "막차 시간 확인",
    "여행·숙박" to "호텔에 짐 맡기기",
    "카페·식당" to "커피 한 잔의 여유",
    "친구·관계" to "주말에 만날까?",
    "업무" to "회의 시간 변경",
)

private val community = listOf(
    "쇼핑" to "재킷 교환하기",
    "학교·학습" to "도서관 이용 방법",
    "건강·진료" to "병원 진료 예약",
    "취미·여가" to "공연 표 예매하기",
    "생활 서비스" to "택배 보내기",
    "처음 만난 이웃" to "먼저 말 걸기",
)

@Preview(name = "표지 · 생활 EN", widthDp = 664, heightDp = 760)
@Composable
private fun EverydayEnglish() = Covers("en", everyday)

@Preview(name = "표지 · 생활 JA", widthDp = 664, heightDp = 760)
@Composable
private fun EverydayJapanese() = Covers("ja", everyday)

@Preview(name = "표지 · 학교와 여가 EN", widthDp = 664, heightDp = 760)
@Composable
private fun CommunityEnglish() = Covers("en", community)

@Preview(name = "표지 · 학교와 여가 JA", widthDp = 664, heightDp = 760)
@Composable
private fun CommunityJapanese() = Covers("ja", community)

@Composable
private fun Covers(lang: String, examples: List<Pair<String, String>>) {
    StudyTheme(lang) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            for (pair in examples.chunked(2)) {
                Row(Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    for ((category, title) in pair) {
                        val line = Line(false, if (lang == "en") "Hello!" else "こんにちは。", "안녕하세요.", emptyList())
                        val practice = Practice(title, lang, title, category, title, 1, listOf(line))
                        Column(Modifier.weight(1f)) {
                            Icon(
                                categoryIcon(category), contentDescription = null,
                                modifier = Modifier.padding(start = 8.dp, bottom = 4.dp).size(20.dp),
                                tint = MaterialTheme.colorScheme.primary,
                            )
                            Cover(practice, Suggestion(0, "", line, null)) {}
                        }
                    }
                }
            }
        }
    }
}
