package io.github.miinhho.study.practice

import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.StudyState
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import java.io.File
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class PracticeCatalogTest {
    private val usage = Usage(7, 13, "got up", "get up", "rise", "일어나다")
    private val reply = Line(true, "I just got up.", "방금 일어났어.", listOf(usage))
    private val train = Practice(
        "train", "en", "막차를 놓칠 것 같아", "여행·이동", "역으로 가는 길", 50,
        listOf(Line(false, "Which platform?", "몇 번 승강장이야?", emptyList())),
        tags = listOf("교통"),
    )
    private val morning = Practice(
        "morning", "en", "늦잠을 잔 아침", "일상", "약속 시간 직전", 10,
        listOf(Line(false, "Are you ready?", "준비됐어?", emptyList()), reply),
    )
    private val word = Word("w", "en", "get up", "rise", "일어나다", 1, "2026-12-01", emptyList())
    private val state = StudyState(practices = listOf(morning, train), now = 100)

    private fun catalogFor(state: StudyState, category: String? = null): PracticeCatalog {
        val zone = ZoneId.systemDefault()
        val day = Instant.ofEpochMilli(state.now).atZone(zone).toLocalDate()
        return PracticeCatalog(readyPractices(state.practices, state.lang), state.progress, day, zone, category)
    }

    @Test
    fun generatorCategoriesHaveDistinctCoversAndIcons() {
        val covers = Json.decodeFromString<Map<String, String>>(File("../../contracts/category-covers.json").readText())
        assertEquals(11, covers.size)
        assertEquals(covers.size, covers.values.toSet().size)
        assertEquals(covers.size, covers.keys.map(::categoryIcon).toSet().size)
        for ((category, name) in covers) {
            val motif = CoverMotif.valueOf(name)
            assertTrue(category, motif != CoverMotif.DIALOGUE)
            val practice = train.copy(category = category)
            assertEquals(category, CoverScene(motif, false), practice.coverScene())
            assertEquals(category, CoverScene(motif, true), practice.copy(lang = "ja").coverScene())
        }
    }

    @Test
    fun categoryFixesTheIllustrationAndLanguageSelectsThePalette() {
        val bus = train.copy(
            id = "airport", title = "공항 가는 버스", situation = "정류장에서 길 묻기",
            tags = listOf("버스"), createdAt = 1234,
        )
        assertEquals(CoverScene(CoverMotif.RAIL, false), train.coverScene())
        assertEquals(train.coverScene(), bus.coverScene())
        assertEquals(CoverScene(CoverMotif.RAIL, true), bus.copy(lang = "ja").coverScene())
    }

    @Test
    fun categoryArtworkUsesWholeLabelsAndFallsBackToDialogue() {
        val cases = mapOf(
            "여행·이동" to CoverMotif.RAIL,
            "공항버스" to CoverMotif.BUS, "숙박" to CoverMotif.TRAVEL,
            "식당" to CoverMotif.MEAL, "평생 교육" to CoverMotif.STUDY,
            "건강 관리" to CoverMotif.HEALTH, "처음 만난 이웃" to CoverMotif.DIALOGUE,
            "Business" to CoverMotif.WORK, "bus" to CoverMotif.BUS, "busy" to CoverMotif.DIALOGUE,
        )
        for ((category, expected) in cases) {
            assertEquals(category, expected, train.copy(category = category).coverScene().motif)
        }
    }

    @Test
    fun coldStartAndOpenedExclusion() {
        val gated = state.copy(
            practices = state.practices + train.copy(id = "ja", lang = "ja") + train.copy(id = "empty", lines = emptyList()),
        )
        assertEquals(listOf(train, morning), catalogFor(gated).list(0))
        val progress = mapOf(
            "morning" to Progress("morning", savedAt = 2),
            "train" to Progress("train", firstAt = 1, lastAt = 5, savedAt = 4),
        )
        val catalog = catalogFor(gated.copy(progress = progress))
        assertEquals(listOf(morning), catalog.list(0))
        assertEquals(listOf(train), catalog.list(1))
        assertEquals(listOf(train, morning), catalog.list(2))
        assertTrue(catalogFor(gated.copy(progress = progress), train.category).fresh.isEmpty())
    }

    @Test
    fun recommendationsAndExamplesAreIndependentOfReviewHistory() {
        val both = morning.copy(lines = listOf(reply.copy(mine = false), reply))
        val pool = state.copy(practices = listOf(train, both))
        for (memory in listOf(null, Memory("w", due = 100, rating = 1), Memory("w", due = 150, rating = 2))) {
            val catalog = catalogFor(pool.copy(words = listOf(word.copy(memory = memory))))
            assertEquals(listOf(train, both), catalog.list(0))
            assertEquals(listOf(train, both), catalog.highlights)
            assertEquals(reply, catalog.suggestion(both).example)
            assertEquals(usage.lemma, catalog.suggestion(both).exampleKeyword)
            assertEquals(train.lines.first(), catalog.suggestion(train).example)
        }
    }

    @Test
    fun highlightsUseLocalMidnightAndFallBackToEarlierUnread() {
        val midnight = LocalDate.of(2026, 12, 25).atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli()
        val yesterday = train.copy(createdAt = midnight - 1)
        val today = morning.copy(createdAt = midnight)
        val current = state.copy(practices = listOf(yesterday, today), now = midnight + 10)
        val catalog = catalogFor(current)
        assertEquals(listOf(today), catalog.highlights)
        assertEquals(listOf(today, yesterday), catalog.list(0))
        val opened = catalogFor(current.copy(progress = mapOf(today.id to Progress(today.id, firstAt = midnight))))
        assertTrue(opened.today.isEmpty())
        assertEquals(listOf(yesterday), opened.highlights)
        assertEquals(listOf(yesterday), opened.list(0))
        assertEquals(listOf(yesterday), catalogFor(current.copy(practices = listOf(yesterday))).highlights)
    }

    @Test
    fun recommendationsRotateCategoriesWhileNewestKeepsCreationOrder() {
        val airport = train.copy(id = "airport", createdAt = 60)
        val catalog = catalogFor(state.copy(practices = state.practices + airport))
        assertEquals(listOf(airport, morning, train), catalog.highlights)
        assertEquals(listOf(airport, train, morning), catalog.list(0, PracticeOrder.NEWEST))
    }

    @Test
    fun sharedTagsCarryInterestAcrossCategories() {
        val prior = train.copy(id = "prior", category = "업무", tags = listOf("아침"))
        val relevant = morning.copy(tags = listOf("아침"))
        val catalog = catalogFor(
            state.copy(
                practices = listOf(prior, relevant, train),
                progress = mapOf(prior.id to Progress(prior.id, firstAt = 3, lastAt = 4)),
            ),
        )
        assertEquals(listOf(relevant, train), catalog.list(0))
    }

    @Test
    fun lastOpenUsesRecordedLocalDateAndNotDeliveryTime() {
        val progress = mapOf(
            "train" to Progress("train", firstAt = 1, lastAt = 7),
            "morning" to Progress("morning", firstAt = 2, lastAt = 6),
        )
        val events = listOf(
            Event("b", "en", "open", 7, "2026-12-05", "train"),
            Event("a", "en", "open", 1, "2026-12-04", "train"),
        )
        val catalog = catalogFor(state.copy(progress = progress, events = events))
        assertTrue(catalog.fresh.isEmpty())
        val recent = catalog.browse(1, PracticeOrder.DEFAULT, events)
        assertEquals(listOf(train, morning), recent.entries)
        assertEquals("2026-12-05", recent.history?.lastDay(train))
        assertEquals(null, catalog.browse(1, PracticeOrder.NEWEST, events).history)
    }

    @Test
    fun searchIncludesTranslationLemmaAndContextMeaning() = runBlocking {
        val catalog = PracticeSearchIndex(listOf(train, morning))
        for (query in listOf(" just GOT ", "방금", "GET UP", "일어나다")) {
            assertEquals(query, listOf(PracticeMatch(morning, reply, 1)), catalog.search(query))
        }
        assertEquals(PracticeMatch(morning, morning.lines.first()), catalog.search("늦잠").single())
        assertTrue(catalog.search(" ").first().lineIndex == null)
        assertEquals(listOf(train, morning), catalog.search(" ").map { it.practice })
        assertTrue(catalog.search("知らない").isEmpty())
    }
}
