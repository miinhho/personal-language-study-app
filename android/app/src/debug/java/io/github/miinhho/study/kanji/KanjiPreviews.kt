package io.github.miinhho.study.kanji

import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.review.ReviewAnswer
import io.github.miinhho.study.review.ReviewUiState
import io.github.miinhho.study.review.intervals
import io.github.miinhho.study.ui.StudyTheme
import io.github.miinhho.study.ui.HomeFrame
import io.github.miinhho.study.ui.StudyTab

private val luggage = Encounter(Source("station", 0, Usage(0, 2, "荷物", "荷物", "bag", "짐")), null)
private val load = CharacterInfo("荷", "연 하, 연꽃 하", listOf("に", "になう"), listOf("カ"), listOf("はす"))
private val goods = CharacterInfo("物", "물건 물", listOf("もの"), listOf("ブツ"))
private val saved = Word("k", "ja", "荷", "kanji:荷", "짐 하", 0, "2026-12-20", listOf(luggage.source))
private val packing = Encounter(Source("trip", 0, Usage(0, 3, "荷造り", "荷造り", "pack",
    "여행을 떠나기 전에 짐을 꾸리고 정리하는 일")), null)

@Preview(widthDp = 360, heightDp = 660)
@Composable
internal fun EmptyKanjiBook() = StudyTheme("ja") {
    KanjiList(Shelf(emptyList(), luggage), emptySet(), {}, {}) {
        KanjiChoices(listOf(load to false, goods to false), {}, {})
    }
}

@Preview(widthDp = 360, heightDp = 660)
@Composable
internal fun PersonalKanjiBook() = StudyTheme("ja") {
    val entry = KanjiEntry(saved, load, listOf(packing, luggage))
    HomeFrame("ja", StudyTab.KANJI) {
        KanjiList(Shelf(listOf(entry), null), setOf(saved.id), {}, {}, {})
    }
}

@Preview(widthDp = 320, heightDp = 660, fontScale = 1.2f)
@Composable
internal fun KanjiAnswer() = StudyTheme("ja") {
    val answer = ReviewAnswer(null, null, intervals(saved, saved.collectedAt))
    KanjiQuestion(ReviewUiState.Card(saved, 0, 1, emptyList(), answer), load, {}, {}, {}) {
        WordHeading(luggage, "荷")
        WordHeading(packing, "荷")
    }
}
