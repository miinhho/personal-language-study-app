package io.github.miinhho.study.practice

import io.github.miinhho.study.model.Event
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Usage
import java.io.File
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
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
    private data class CatalogFixture(
        val practices: List<Practice>,
        val now: Long,
        val progress: Map<String, Progress> = emptyMap(),
    )

    private val state = CatalogFixture(practices = listOf(morning, train), now = 100)

    private fun catalogFor(state: CatalogFixture, category: String? = null): PracticeCatalog {
        val zone = ZoneId.systemDefault()
        val day = Instant.ofEpochMilli(state.now).atZone(zone).toLocalDate()
        return PracticeCatalog(readyPractices(state.practices, "en"), state.progress, day, zone, category)
    }

    @Test
    fun homeReusesResultsOnlyForTheSamePracticesProgressAndLocalDay() {
        val home = HomeRecommendations("en")
        val day = LocalDate.ofEpochDay(0) to ZoneId.of("UTC")
        val tomorrow = day.first.plusDays(1) to day.second
        val items = listOf(morning, train.copy(createdAt = 86_400_000))
        val initial = home.resolve(items, state.progress, day)
        assertSame(initial, home.resolve(items, state.progress, day))
        assertEquals("morning", initial.highlights.single().id)
        assertEquals("train", home.resolve(items, state.progress, tomorrow).highlights.single().id)
        val seen = mapOf(train.id to Progress(train.id, firstAt = 100))
        val remaining = home.resolve(items, seen, tomorrow)
        assertEquals(listOf("train", "morning"), remaining.highlights.map { it.id })
        assertTrue(remaining.highlights.first().resume)
        val resumed = mapOf(train.id to Progress(train.id, firstAt = 100, offset = 3))
        assertSame(remaining, home.resolve(items, resumed, tomorrow))
        val saved = mapOf(train.id to Progress(train.id, firstAt = 100, savedAt = 300))
        assertEquals(1, home.resolve(items, saved, tomorrow).counts.saved)
        val done = mapOf(train.id to Progress(train.id, firstAt = 100, completedAt = 301))
        assertEquals("morning", home.resolve(items, done, tomorrow).highlights.single().id)
        assertEquals(0, home.resolve(items.drop(1), done, tomorrow).counts.pending)
        assertEquals(1, home.resolve(items.drop(1), seen, tomorrow).counts.pending)
        val pacific = tomorrow.first to ZoneId.of("America/Los_Angeles")
        assertEquals(2, home.resolve(items, state.progress, pacific).highlights.size)
    }

    @Test
    fun extendingAQueryCanMoveTheMatchToAnotherLineAndShorteningRestoresOtherDialogues() = runBlocking {
        val question = Line(false, "The train?", "기차?", emptyList())
        val index = PracticeSearchIndex(listOf(morning.copy(lines = listOf(question, reply)), train))
        assertEquals(2, index.search("t").size)
        assertEquals(0, index.search("t").first().lineIndex)
        assertEquals(1, index.search("got").single().lineIndex)
        assertEquals(2, index.search("t").size)
        assertTrue(index.search("absent").isEmpty())
        assertEquals(2, index.search("").size)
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
    fun onlyCompletionRemovesAPracticeFromPendingAndSavingIsIndependent() {
        val gated = state.copy(
            practices = state.practices + train.copy(id = "ja", lang = "ja") + train.copy(id = "empty", lines = emptyList()),
        )
        assertEquals(listOf(train, morning), catalogFor(gated).list(0))
        val progress = mapOf(
            "morning" to Progress("morning", savedAt = 2),
            "train" to Progress("train", firstAt = 1, lastAt = 5, savedAt = 4),
        )
        val opened = catalogFor(gated.copy(progress = progress))
        assertEquals(listOf(train, morning), opened.list(0))
        assertTrue(opened.list(1).isEmpty())
        assertEquals(1, opened.home().categoryRows.flatten().toMap()[train.category])
        val done = progress + ("train" to progress.getValue("train").copy(completedAt = 8))
        val catalog = catalogFor(gated.copy(progress = done))
        assertEquals(listOf(morning), catalog.list(0))
        assertEquals(listOf(train), catalog.list(1))
        assertEquals(listOf(train, morning), catalog.list(2))
        assertTrue(catalogFor(gated.copy(progress = done), train.category).pending.isEmpty())
        assertEquals(0, catalog.home().categoryRows.flatten().toMap()[train.category])
    }

    @Test
    fun reopeningChangesTheResumePickWithoutHidingOtherStartedPractices() {
        val home = HomeRecommendations("en")
        val day = LocalDate.ofEpochDay(0) to ZoneId.of("UTC")
        val opened = mapOf(
            train.id to Progress(train.id, firstAt = 1, lastAt = 1),
            morning.id to Progress(morning.id, firstAt = 2, lastAt = 2),
        )
        val reopened = opened + (train.id to opened.getValue(train.id).copy(lastAt = 3))
        assertEquals(morning.id, home.resolve(state.practices, opened, day).highlights.first().id)
        assertEquals(listOf(train.id, morning.id), home.resolve(state.practices, reopened, day).highlights.map { it.id })
        assertEquals(listOf(train, morning), catalogFor(state.copy(progress = reopened)).list(0))
    }

    @Test
    fun suggestionPrefersALearnerLineWithExpressions() {
        val both = morning.copy(lines = listOf(reply.copy(mine = false), reply))
        val pool = state.copy(practices = listOf(train, both))
        val catalog = catalogFor(pool)
        assertEquals(listOf(train, both), catalog.list(0))
        assertEquals(listOf(train, both), catalog.highlights)
        assertEquals(reply, catalog.suggestion(both).example)
        assertEquals(usage.lemma, catalog.suggestion(both).exampleKeyword)
        assertEquals(train.lines.first(), catalog.suggestion(train).example)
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
        assertEquals(listOf(today, yesterday), opened.highlights)
        assertEquals(listOf(today, yesterday), opened.list(0))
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
                progress = mapOf(prior.id to Progress(prior.id, firstAt = 3, lastAt = 4, completedAt = 5)),
            ),
        )
        assertEquals(listOf(relevant, train), catalog.list(0))
    }

    @Test
    fun completionUsesRecordedLocalDateAndReopeningDoesNotReorderIt() {
        val progress = mapOf(
            "train" to Progress("train", firstAt = 1, lastAt = 5, completedAt = 7),
            "morning" to Progress("morning", firstAt = 2, lastAt = 9, completedAt = 6),
        )
        val events = listOf(
            Event("b", "en", "completion", 7, "2026-12-05", "train"),
            Event("a", "en", "open", 1, "2026-12-04", "train"),
        )
        val catalog = catalogFor(state.copy(progress = progress))
        assertTrue(catalog.pending.isEmpty())
        val recent = catalog.browse(1, PracticeOrder.DEFAULT, events)
        assertEquals(listOf(train, morning), recent.entries)
        assertEquals(train.id, catalog.home().recent?.id)
        val completed = catalog.display(BrowseSelection(null, 1), events)
        assertTrue(completed.entries.all { it.practice.canArrange })
        assertEquals("2026-12-05", recent.history?.lastDay(train))
        assertEquals(null, catalog.browse(1, PracticeOrder.NEWEST, events).history)
    }

    @Test
    fun onlyChronologicalHistorySubscribesToEventDates() = runBlocking {
        val opened = state.copy(progress = mapOf(train.id to Progress(train.id, firstAt = 1, lastAt = 5, completedAt = 7)))
        val tabs = MutableStateFlow(BrowseSelection(null, 0))
        val events = MutableStateFlow(listOf(Event("a", "en", "completion", 7, "2026-12-05", train.id)))
        val rendered = Channel<BrowseUiState>(Channel.UNLIMITED)
        val job = launch {
            browsePages(flowOf(catalogFor(opened)), tabs, events).collect { rendered.send(it) }
        }
        try {
            withTimeout(5_000) {
                assertEquals(listOf(morning.id), rendered.receive().entries.map { it.practice.id })
                assertEquals(0, events.subscriptionCount.value)
                tabs.value = BrowseSelection(null, 1)
                assertEquals("2026-12-05", rendered.receive().entries.single().section)
                assertEquals(1, events.subscriptionCount.value)
                tabs.value = BrowseSelection(null, 1, PracticeOrder.NAME)
                assertEquals(null, rendered.receive().entries.single().section)
                assertEquals(0, events.subscriptionCount.value)
                tabs.value = BrowseSelection(null, 1)
                assertEquals("2026-12-05", rendered.receive().entries.single().section)
            }
        } finally {
            job.cancelAndJoin()
        }
        assertEquals(0, events.subscriptionCount.value)
    }

    @Test
    fun bookmarkUpdatesReuseMatchingLinesAndClearingQueryReturnsTheLazyIndex() = runBlocking {
        val index = PracticeSearchIndex(listOf(morning, train))
        val records = MutableStateFlow<Map<String, Progress>>(emptyMap())
        val input = MutableStateFlow("방금")
        val model = PracticeSearchViewModel(flowOf(index), records)
        val rendered = Channel<PracticeSearchUiState>(Channel.UNLIMITED)
        val job = launch {
            model.results(input).collect { rendered.send(it) }
        }
        try {
            withTimeout(5_000) {
                val matched = rendered.receive()
                assertEquals(1, matched.matches.single().lineIndex)
                records.value = mapOf(morning.id to Progress(morning.id, savedAt = 55))
                val saved = rendered.receive()
                assertSame(matched.matches, saved.matches)
                assertEquals(55L, saved.progress[morning.id]?.savedAt)
                input.value = " "
                val all = rendered.receive()
                assertSame(index.all, all.matches)
                assertEquals(null, all.matches.first().lineIndex)
            }
        } finally {
            job.cancelAndJoin()
        }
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
