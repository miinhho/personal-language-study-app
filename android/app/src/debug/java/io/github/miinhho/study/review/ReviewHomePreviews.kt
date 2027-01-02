package io.github.miinhho.study.review

import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.ui.HomeFrame
import io.github.miinhho.study.ui.StudyTab
import io.github.miinhho.study.ui.StudyTheme

@Composable
private fun ReviewSample(lang: String, state: ReviewHomeState) {
    StudyTheme(lang) {
        HomeFrame(lang, StudyTab.REVIEW) {
            ReviewHomeScreen(state, {}, {}, {}, {})
        }
    }
}

@Preview(widthDp = 380, heightDp = 724)
@Preview(widthDp = 320, heightDp = 640, fontScale = 1.3f)
@Composable
private fun JapaneseReview() = ReviewSample("ja", ReviewHomeState(7, 3, listOf(
    Exercise("train", "막차를 놓칠 것 같아", "막차는 몇 시야?"),
    Exercise("bus", "공항 가는 버스", "이 버스는 공항에 가나요?"),
    Exercise("coffee", "커피 한 잔의 여유", "무엇을 드릴까요?"),
)))

@Preview(widthDp = 380, heightDp = 724)
@Composable
private fun EnglishReview() = ReviewSample("en", ReviewHomeState(0, 0, emptyList()))
