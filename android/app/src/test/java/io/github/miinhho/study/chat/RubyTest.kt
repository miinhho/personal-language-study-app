package io.github.miinhho.study.chat

import androidx.compose.ui.text.AnnotatedString
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.rubySpans
import io.github.miinhho.study.ui.GroupWrap
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class RubyTest {
    @Test
    fun preservesKanaAndAttachesOnlyToKanji() {
        val text = "荷物を預けてもいいですか？"
        assertEquals(
            listOf(Ruby(0, 2, "にもつ"), Ruby(3, 4, "あず")),
            rubySpans(text, "にもつをあずけてもいいですか"),
        )
        val changing = "品川で乗り換えます。"
        assertEquals(
            listOf(Ruby(0, 2, "しながわ"), Ruby(3, 4, "の"), Ruby(5, 6, "か")),
            rubySpans(changing, "しながわでのりかえます。"),
        )
    }

    @Test
    fun preservesCompoundsAndMixedScripts() {
        assertEquals(
            listOf(Ruby(0, 2, "きょう"), Ruby(8, 10, "さんじ")),
            rubySpans("今日のチェックは3時", "きょうのちぇっくはさんじ"),
        )
        assertEquals(emptyList<Ruby>(), rubySpans("ありがとう", "ありがとう"))
    }

    @Test
    fun keepsInteriorStopsWhenReadingOmitsFinalPunctuation() {
        val text = "次の快速が便利ですよ。品川で乗り換えます。"
        val labels = rubySpans(text, "つぎのかいそくがべんりですよ。しながわでのりかえます")
        assertEquals(listOf("つぎ", "かいそく", "べんり", "しながわ", "の", "か"), labels.map { it.kana })
    }

    @Test
    fun declinesUncertainOrUnmatchedReadings() {
        assertEquals(emptyList<Ruby>(), rubySpans("空の色", "そらののいろ"))
        assertEquals(emptyList<Ruby>(), rubySpans("駅まで", "えきから"))
    }

    @Test
    fun wordJoinersProtectOnlyGroupInteriorsAndNeverSplitSurrogates() {
        val text = "🚆𠮷田で乗り換え"
        val spans = rubySpans(text, "🚆よしだでのりかえ")
        assertEquals(Ruby(2, 5, "よしだ"), spans.first())
        val wrapped = GroupWrap(text, spans).filter(AnnotatedString(text))
        assertEquals("🚆𠮷\u2060田で乗り換え", wrapped.text.text)
        with(wrapped.offsetMapping) {
            for (offset in 0..text.length) {
                assertEquals(offset, transformedToOriginal(originalToTransformed(offset)))
            }
            val tap = wrapped.text.text.indexOf('田')
            assertEquals(text.indexOf('田'), transformedToOriginal(tap))
            assertFalse(text[transformedToOriginal(tap)].isLowSurrogate())
        }
    }
}
