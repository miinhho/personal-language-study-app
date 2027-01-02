package io.github.miinhho.study.chat

import androidx.compose.ui.text.AnnotatedString
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.ui.GroupWrap
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class RubyTest {
    @Test
    fun wordJoinersProtectOnlyGroupInteriorsAndNeverSplitSurrogates() {
        val text = "🚆𠮷田で乗り換え"
        val spans = listOf(Ruby(2, 5, "よしだ"), Ruby(6, 7, "の"), Ruby(8, 9, "か"))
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
