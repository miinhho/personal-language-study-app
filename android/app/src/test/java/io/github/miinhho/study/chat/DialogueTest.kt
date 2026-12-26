package io.github.miinhho.study.chat

import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DialogueTest {
    private val arrive = Usage(4, 11, "make it", "make it", "arrive", "시간에 맞춰 오다")
    private val hurry = Usage(2, 5, "急いで", "急ぐ", "hurry", "서두르다")
    private val practice = Practice(
        "p", "en", "역에서", "여행", "막차를 타러 간다", 1,
        listOf(
            Line(false, "Can make it!", "갈 수 있어!", listOf(arrive)),
            Line(true, "🚆急いでね", "서둘러.", listOf(hurry), "いそいでね"),
        ),
    )

    @Test
    fun tapUsesWholeExpressionAndRangeUsesOriginalUtf16() {
        assertEquals(arrive, practice.tapSource(0, 8)?.usage)
        assertEquals(arrive, practice.rangeSource(0, 4, 11)?.usage)
        assertEquals("Can", practice.tapSource(0, 0)?.usage?.surface)
        assertNull(practice.tapSource(0, 11))
        assertEquals(hurry, practice.tapSource(1, 2)?.usage)
        assertEquals(hurry, practice.tapSource(1, 4)?.usage)
        assertNull(practice.rangeSource(1, 1, 3))
        assertNull(practice.rangeSource(1, 0, 1))
        assertNull(practice.rangeSource(1, 2, 7))
        assertEquals(
            Source("p", 1, Usage(0, 5, "🚆急いで", "🚆急いで", "manual:p:1:0:5", "서둘러.")),
            practice.rangeSource(1, 0, 5),
        )
    }

    private val voice = FakeSpeech()
    private val positions = mutableListOf<Pair<Int, Int>>()
    private val heard = mutableListOf<Pair<Int, Boolean>>()
    private var unavailable = false

    @Test
    fun aSupplementaryHanCharacterCanBeTappedOutsideMappedExpressions() {
        val japanese = practice.copy(lang = "ja", lines = listOf(Line(true, "𠮷", "길할 길", emptyList())))
        assertEquals("𠮷", japanese.tapSource(0, 0)?.usage?.surface)
    }

    private fun player(line: Int = 0, offset: Int = 0) = DialoguePlayer(
        practice.lines, line, offset, voice,
        position = { n, i -> positions.add(n to i) },
        heard = { n, repeating -> heard.add(n to repeating) },
        unavailable = { unavailable = true },
    )

    @Test
    fun pauseAndSpeedChangesResumeFromAbsoluteWordStart() {
        val player = player()
        player.toggle(1f)
        voice.range(4)
        player.pause()
        assertEquals(listOf(0 to 4), positions)
        assertFalse(player.state.value.playing)
        player.toggle(1f)
        assertEquals("make it!", voice.text)
        voice.range(5)
        player.changeSpeed(.8f)
        assertEquals("it!", voice.text)
        assertEquals(.8f, voice.rate)
        player.close()
        assertEquals(0 to 9, positions.last())
        assertTrue(voice.closed)
    }

    @Test
    fun repeatReplaysOneSentenceThenAdvancesAndStops() {
        val player = player()
        player.repeatLine(0, 1f)
        voice.done()
        assertEquals(listOf(0 to false, 0 to true), heard)
        player.repeatLine(0, 1f)
        voice.done()
        assertEquals(1 to false, heard.last())
        assertEquals(1 to 0, positions.last())
        voice.done()
        assertFalse(player.state.value.playing)
        assertEquals(1 to 6, positions.last())
        player.toggle(1f)
        assertEquals(0, player.state.value.line)
        assertEquals(0 to 0, positions.last())
    }

    @Test
    fun engineInterruptionSavesTheCursorAndLoopRestartsAtZero() {
        val player = player()
        player.toggle(1f)
        voice.range(4)
        voice.interrupted()
        assertEquals(Playback(offset = 4), player.state.value)
        assertFalse(unavailable)
        player.repeatLine(0, 1f)
        assertEquals(listOf(0 to 4, 0 to 0), positions)
        assertEquals("Can make it!", voice.text)
        assertTrue(player.state.value.repeating)
    }

    @Test
    fun failedUtterancesDoNotCountAsHeardOrAdvance() {
        val player = player(1, 1)
        voice.fail = true
        player.toggle(1f)
        assertEquals("🚆急いでね", voice.text)
        assertTrue(unavailable)
        assertTrue(heard.isEmpty())
        assertEquals(Playback(line = 1), player.state.value)
    }

    private class FakeSpeech : Speech {
        var text = ""
        var rate = 1f
        var closed = false
        var fail = false
        lateinit var done: () -> Unit
        lateinit var interrupted: () -> Unit
        lateinit var range: (Int) -> Unit

        override fun speak(
            text: String,
            speed: Float,
            started: () -> Unit,
            range: (Int) -> Unit,
            done: () -> Unit,
            interrupted: () -> Unit,
            error: () -> Unit,
        ) {
            this.text = text
            this.rate = speed
            this.range = range
            this.done = done
            this.interrupted = interrupted
            if (fail) error() else started()
        }

        override fun stop() = Unit
        override fun close() { closed = true }
    }
}
