package io.github.miinhho.study.chat

import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.validate
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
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
    fun selectionKeepsTheOriginalCardAcrossSentenceEndingsOnly() {
        assertEquals(arrive, practice.rangeSource(0, 4, 12)?.usage)
        val text = "🚆この電車で合っていますか？！"
        fun card(end: Int): Usage {
            val quote = text.substring(2, end)
            return Usage(2, end, quote, quote, "chunk:p:0:2:$end", "이 전철이 맞나요?")
        }
        fun select(end: Int, vararg cards: Usage): Usage {
            val line = Line(true, text, "이 전철이 맞나요?", emptyList(), chunks = cards.toList())
            return practice.copy(lang = "ja", lines = listOf(line)).rangeSource(0, 2, end)!!.usage
        }
        val short = card(text.length - 2)
        val full = card(text.length)
        assertEquals(short, select(full.end, short))
        assertEquals(full, select(short.end, full))
        assertEquals(full, select(full.end, short, full))
        assertTrue(select(full.end - 1, short, full).sense.startsWith("manual:"))
        assertTrue(select(short.end - 1, short).sense.startsWith("manual:"))
    }

    @Test
    fun nestedChunksUseCanonicalOrderAndRemainSelectableFromEveryRange() {
        val text = "We make it in time."
        fun chunk(start: Int, end: Int): Usage {
            val surface = text.substring(start, end)
            return Usage(start, end, surface, surface, "chunk:p:0:$start:$end", "뜻")
        }
        val word = Usage(14, 18, "time", "time", "time", "시간")
        val chunks = listOf(chunk(3, 18), chunk(3, 10), chunk(8, 18), chunk(11, 18))
        val sample = Practice("p", "en", "약속", "일상", "약속에 관해 말한다", 1,
            listOf(Line(true, text, "제시간에 해내자.", listOf(word), chunks = chunks),
                Line(false, "Yes.", "응.", emptyList())))
        sample.validate()
        assertEquals(word, sample.tapSource(0, 15)?.usage)
        assertEquals(chunks[1], sample.tapSource(0, 9)?.usage)
        assertEquals(listOf(chunks[3], chunks[2], chunks[0]),
            sample.alternatives(Source("p", 0, word)).map { it.usage })
        assertEquals(setOf(word, chunks[1], chunks[2], chunks[3]),
            sample.alternatives(Source("p", 0, chunks[0])).map { it.usage }.toSet())
        assertEquals(chunks[1], sample.rangeSource(0, 3, 10)?.usage)
        val manual = requireNotNull(sample.rangeSource(0, 3, 13))
        assertEquals("manual:p:0:3:13", manual.usage.sense)
        assertTrue(sample.alternatives(manual).any { it.usage == chunks[0] })
        fun invalid(changed: List<Usage>) = assertThrows(IllegalArgumentException::class.java) {
            sample.copy(lines = listOf(sample.lines[0].copy(chunks = changed), sample.lines[1])).validate()
        }
        invalid(listOf(chunks[1], chunks[0]))
        invalid(listOf(chunks[0], chunks[0]))
        invalid(listOf(chunk(14, 18)))
        val nine = (1..9).reversed().map { chunk(3, it + 8) }
        sample.copy(lines = listOf(sample.lines[0].copy(chunks = nine.take(8)), sample.lines[1])).validate()
        invalid(nine)
    }

    @Test
    fun chunksOverlapWordsAndRoundTripWithoutBreakingLegacyLines() {
        val word = Usage(4, 8, "make", "make", "make", "만들다")
        val chunk = Usage(4, 11, "make it", "make it", "chunk:p:0:4:11", "해내다")
        val sample = Practice(
            "p", "en", "약속", "일상", "약속에 관해 말한다", 1,
            listOf(Line(true, "Can make it!", "할 수 있어!", listOf(word), chunks = listOf(chunk)),
                Line(false, "Yes.", "응.", emptyList())),
        )
        sample.validate()
        assertEquals(sample, Json.decodeFromString<Practice>(Json.encodeToString(Practice.serializer(), sample)))
        assertEquals(word, sample.tapSource(0, 5)?.usage)
        assertEquals(chunk, sample.tapSource(0, 9)?.usage)
        assertEquals(word, sample.rangeSource(0, 4, 8)?.usage)
        assertEquals(chunk, sample.alternatives(Source("p", 0, word)).single().usage)
        assertEquals(chunk, sample.rangeSource(0, 4, 11)?.usage)
        assertEquals(word, sample.alternatives(Source("p", 0, chunk)).single().usage)
        assertThrows(IllegalArgumentException::class.java) {
            sample.copy(lines = listOf(sample.lines[0].copy(chunks = listOf(chunk.copy(sense = "wrong"))), sample.lines[1])).validate()
        }
        assertThrows(IllegalArgumentException::class.java) {
            sample.copy(lines = listOf(sample.lines[0].copy(chunks = listOf(chunk, chunk)), sample.lines[1])).validate()
        }
        assertThrows(IllegalArgumentException::class.java) {
            sample.copy(lines = listOf(
                sample.lines[0].copy(uses = listOf(word.copy(sense = "chunk:p:0:4:8"))), sample.lines[1],
            )).validate()
        }
        val legacy = Json.encodeToString(Practice.serializer(), sample.copy(lines = sample.lines.map { it.copy(chunks = emptyList()) }))
        assertFalse(legacy.contains("chunks"))
        assertTrue(Json.decodeFromString<Practice>(legacy).lines.all { it.chunks.isEmpty() })
    }

    @Test
    fun tappingJapaneseWordKeepsOverlappingRequestAvailable() {
        val text = "🚆荷物を預けてもいいですか？"
        val word = Usage(2, 4, "荷物", "荷物", "luggage", "짐")
        val phrase = text.substring(2, text.lastIndex)
        val request = Usage(2, text.lastIndex, phrase, phrase, "chunk:p:0:2:${text.lastIndex}", "짐을 맡겨도 될까요?")
        val line = Line(true, text, request.meaning, listOf(word), chunks = listOf(request))
        val sample = practice.copy(lang = "ja", lines = listOf(line))
        val pick = requireNotNull(sample.tapSource(0, 3))
        assertEquals(word, pick.usage)
        assertEquals(request, sample.alternatives(pick).single().usage)
        assertEquals(request, sample.rangeSource(0, 2, text.length)?.usage)
        assertEquals(text, sample.wholeLine(0).usage.surface)
    }

    @Test
    fun legacySentenceCardDoesNotSwallowATappedWord() {
        fun check(lang: String, text: String, target: String, sentence: String) {
            val start = text.indexOf(sentence)
            val end = start + sentence.length
            val chunk = Usage(start, end, sentence, sentence, "chunk:p:0:$start:$end", "어느 승강장이에요?")
            val line = Line(true, text, "번역", emptyList(), chunks = listOf(chunk))
            val sample = practice.copy(lang = lang, lines = listOf(line))
            val pick = requireNotNull(sample.tapSource(0, text.indexOf(target)))
            assertEquals(target, pick.usage.surface)
            assertTrue(pick.usage.sense.startsWith("manual:"))
            assertEquals(line.translation, pick.usage.meaning)
            assertEquals(chunk, sample.alternatives(pick).single().usage)
            assertEquals(chunk, sample.rangeSource(0, start, end)?.usage)
        }
        check("en", "Which platform?", "platform", "Which platform")
        check("ja", "はい。どのホームですか？", "ホーム", "どのホームですか")
    }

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
        position = { n, i, _, _ -> positions.add(n to i) },
        heard = { n, repeating -> heard.add(n to repeating) },
        unavailable = { unavailable = true },
    )

    @Test
    fun pauseAndSpeedChangesResumeFromAbsoluteWordStart() {
        val player = player()
        player.play(1f)
        voice.range(4)
        player.pause()
        assertEquals(listOf(0 to 4), positions)
        assertFalse(player.state.value.playing)
        player.play(1f)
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
    fun latePauseAfterSentenceCompletionAndDuplicatePlayCannotTogglePlayback() {
        val player = player()
        player.playLine(0, 1f)
        player.playLine(0, 1f)
        voice.done()
        player.pause()
        assertFalse(player.state.value.playing)
        assertEquals(listOf(0 to false), heard)

        player.play(1f)
        player.play(1f)
        assertTrue(player.state.value.playing)
        voice.done()
        assertEquals(listOf(0 to false, 1 to false), heard)
    }

    @Test
    fun speakerInterruptsDialogueAndStopsOnTheChosenLineAfterSpeedChange() {
        val player = player(line = 1)
        player.play(1f)
        player.playLine(0, 1f)
        assertEquals("Can make it!", voice.text)
        voice.range(4)
        player.changeSpeed(.8f)
        assertEquals("make it!", voice.text)
        voice.done()
        assertFalse(player.state.value.playing)
        assertEquals(0 to practice.lines.first().text.length, positions.last())
        assertEquals(listOf(1, 0), heard.map { it.first })

        player.play(.8f)
        assertEquals("🚆急いでね", voice.text)
        assertTrue(player.state.value.playing)
    }

    @Test
    fun individuallyPlayedLinesKeepTheirProgressAndCountOnceEvenWithoutStart() {
        val player = player()
        voice.deferStart = true
        player.playLine(1, 1f)
        voice.done()
        assertEquals(setOf(1), player.state.value.finished)
        assertEquals(1 to practice.lines.last().text.length, positions.last())
        player.playLine(0, 1f)
        voice.range(4)
        voice.start()
        voice.done()
        assertEquals(setOf(0, 1), player.state.value.finished)
        assertEquals(listOf(1 to false, 0 to false), heard)
        assertTrue(player.state.value.canReplay(practice.lines))
        player.play(1f)
        assertEquals(practice.lines.first().text, voice.text)
        voice.start()
        assertTrue(player.state.value.finished.isEmpty())
    }

    @Test
    fun changingSpeedDuringStartupKeepsExactlyOnePlayAndOneRepeat() {
        val player = player()
        voice.deferStart = true
        player.repeatLine(0, 1f)
        player.changeSpeed(.8f)
        assertTrue(heard.isEmpty())
        voice.start()
        assertEquals(listOf(0 to false), heard)
        voice.done()
        player.changeSpeed(1f)
        voice.start()
        player.changeSpeed(.8f)
        voice.start()
        assertEquals(listOf(0 to false, 0 to true), heard)
    }

    @Test
    fun speakerRestartsPausedLineAndEndingItsLoopDoesNotAdvance() {
        val player = player()
        player.playLine(0, 1f)
        voice.range(4)
        player.pause()
        assertEquals(0 to 4, positions.last())
        player.playLine(0, 1f)
        assertEquals("Can make it!", voice.text)
        player.repeatLine(0, 1f)
        voice.done()
        assertEquals(0 to true, heard.last())
        player.repeatLine(0, 1f)
        voice.done()
        assertFalse(player.state.value.playing)
        assertEquals(0 to practice.lines.first().text.length, positions.last())
        assertTrue(heard.all { it.first == 0 })
    }

    @Test
    fun endingALoopDuringContinuousPlaybackAdvancesAndStopsAtTheEnd() {
        val player = player()
        player.play(1f)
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
        player.play(1f)
        assertEquals(0, player.state.value.line)
        assertEquals(0 to 0, positions.last())
    }

    @Test
    fun engineInterruptionSavesTheCursorAndLoopRestartsAtZero() {
        val player = player()
        player.play(1f)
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
    fun replayThatNeverStartsKeepsTheCompletedRound() {
        val player = player(1, practice.lines.last().text.length)
        val completed = player.state.value
        voice.fail = true
        player.play(1f)
        assertEquals(completed, player.state.value)
        assertEquals(1 to practice.lines.last().text.length, positions.last())
        assertTrue(heard.isEmpty())
    }

    @Test
    fun failedUtterancesDoNotCountAsHeardOrAdvance() {
        val player = player(1, 1)
        voice.fail = true
        player.play(1f)
        assertEquals("🚆急いでね", voice.text)
        assertTrue(unavailable)
        assertTrue(heard.isEmpty())
        assertEquals(Playback(line = 1), player.state.value)
    }

    private class Timeline {
        val events = mutableListOf<Pair<String, Map<String, Any?>>>()
        val checks = mutableListOf<ProgressCheck>()
        private var clock = 0L
        var finishFrame: () -> Unit = {}
        val metrics = PlaybackMetrics(2, { ++clock }, {
            PlaybackSink { name, fields -> events.add(name to fields.toMap()) }
        }) { finishFrame = it }
        fun rows(name: String) = events.filter { it.first == name }.map { it.second }
    }

    private fun tracked(trace: Timeline) = DialoguePlayer(
        practice.lines, 0, 0, voice,
        position = { _, _, _, check -> if (check != null) trace.checks.add(check) },
        heard = { _, _ -> }, unavailable = {}, metrics = trace.metrics,
    )

    @Test
    fun onlyTheUserRequestedLineCountsAndItsProgressSurvivesAWritingDelay() {
        val trace = Timeline()
        val player = tracked(trace)
        voice.deferStart = true
        player.playLine(1, 1f)
        player.playLine(0, 1f)
        player.changeSpeed(.8f)
        voice.range(4)
        voice.start()
        voice.done()
        trace.metrics.drawn(0, 1f)
        trace.finishFrame()
        player.playLine(1, 1f)
        voice.done()
        trace.checks.last().stored("added")
        player.close()
        trace.checks.first().stored("added")
        trace.finishFrame()
        assertEquals(listOf("range", "done"), trace.rows("playback_started").map { it["signal"] })
        assertEquals(listOf("replaced", "done", "done"), trace.rows("playback_ended").map { it["reason"] })
        val requests = trace.rows("playback_requested")
        assertEquals(3, requests.size)
        val results = trace.rows("progress_checked")
        assertEquals(listOf("not_observed", "full"), results.map { it["indicator"] })
        assertEquals(requests[1]["attempt_id"], results.last()["attempt_id"])
        assertEquals(2, trace.rows("playback_session_summary").single()["unique_finished"])
        assertFalse(trace.events.toString().contains(practice.lines.first().text))
    }

    @Test
    fun duplicateRequestAndFailedSpeechCannotClaimCompletion() {
        val trace = Timeline()
        val player = tracked(trace)
        voice.deferStart = true
        player.playLine(0, 1f)
        player.playLine(0, 1f)
        player.pause("selection")
        voice.fail = true
        player.playLine(0, 1f)
        player.close()
        val requests = trace.rows("playback_requested")
        assertEquals(listOf(true, false, true), requests.map { it["accepted"] })
        assertEquals(listOf(false, true, true), requests.map { it["same_line_retry"] })
        assertEquals(listOf("selection", "tts_error"), trace.rows("playback_ended").map { it["reason"] })
        assertEquals(requests.first()["attempt_id"], trace.rows("playback_ended").first()["attempt_id"])
        assertTrue(trace.rows("playback_started").isEmpty())
        assertTrue(trace.rows("progress_checked").isEmpty())
    }

    @Test
    fun repeatingARecordedLineOnlyAddsSummaryCounts() {
        val trace = Timeline()
        val player = tracked(trace)
        player.repeatLine(0, 1f)
        repeat(20) { voice.done() }
        trace.checks.single().stored("added")
        player.close()
        assertEquals(1, trace.rows("playback_requested").size)
        assertEquals(1, trace.rows("playback_started").size)
        assertEquals(1, trace.rows("playback_ended").size)
        assertEquals(1, trace.rows("progress_checked").size)
        assertEquals(20, trace.rows("playback_session_summary").single()["loop_cycles"])
    }

    @Test
    fun automaticAdvanceChecksThePreviousLineAndReportsOnlyAnomalies() {
        val trace = Timeline()
        val player = tracked(trace)
        player.play(1f)
        voice.done()
        assertEquals(1, player.state.value.line)
        assertEquals(0, trace.checks.single().line)
        trace.checks.single().stored("added")
        trace.metrics.drawn(0, 1f)
        voice.done()
        trace.metrics.drawn(1, 1f)
        trace.checks.last().stored("missing")
        player.close()
        assertEquals(listOf("dialogue", "auto"), trace.rows("progress_checked").map { it["control"] })
        assertEquals(1, trace.rows("playback_started").size)
        assertEquals(1, trace.rows("playback_session_summary").single()["auto_advances"])
    }

    private class FakeSpeech : Speech {
        var text = ""
        var rate = 1f
        var closed = false
        var fail = false
        var deferStart = false
        lateinit var start: () -> Unit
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
            this.start = started
            if (fail) error() else if (!deferStart) started()
        }

        override fun stop() = Unit
        override fun close() { closed = true }
    }
}
