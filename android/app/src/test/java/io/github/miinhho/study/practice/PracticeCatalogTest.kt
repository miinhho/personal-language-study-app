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

    @Test
    fun generatorCategoriesHaveDistinctCoversAndIcons() {
        val categories = File("../../backend/internal/generator/categories.txt")
            .readLines(Charsets.UTF_8).map(String::trim).filter(String::isNotEmpty)
        assertEquals(11, categories.size)
        assertEquals(categories.size, categories.toSet().size)
        val motifs = categories.map { CoverMotif.match(it) }
        assertTrue(motifs.none { it == CoverMotif.DIALOGUE })
        assertEquals(categories.size, motifs.toSet().size)
        assertEquals(categories.size, categories.map(::categoryIcon).toSet().size)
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
            "일상" to CoverMotif.HOME, "여행·이동" to CoverMotif.RAIL,
            "카페·식당" to CoverMotif.COFFEE, "친구·관계" to CoverMotif.FRIENDS,
            "업무" to CoverMotif.WORK, "쇼핑" to CoverMotif.SHOP,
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
        assertEquals(listOf(train, morning), PracticeCatalog(gated).list(0))
        val progress = mapOf(
            "morning" to Progress("morning", savedAt = 2),
            "train" to Progress("train", firstAt = 1, lastAt = 5, savedAt = 4),
        )
        val catalog = PracticeCatalog(gated.copy(progress = progress))
        assertEquals(listOf(morning), catalog.list(0))
        assertEquals(listOf(train), catalog.list(1))
        assertEquals(listOf(train, morning), catalog.list(2))
        assertTrue(PracticeCatalog(gated.copy(progress = progress), train.category).fresh.isEmpty())
    }

    @Test
    fun dueOrDifficultUsageBeatsRecencyAndShowsMatchingLine() {
        fun catalog(memory: Memory) = PracticeCatalog(state.copy(words = listOf(word.copy(memory = memory))))
        val due = catalog(Memory("w", due = 100, rating = 3))
        assertEquals(morning, due.list(0).first())
        assertEquals(reply, due.suggestions.getValue("morning").example)
        assertEquals("get up", due.suggestions.getValue("morning").keyword)
        assertEquals(train, due.list(0, PracticeOrder.NEWEST).first())
        assertEquals(morning, catalog(Memory("w", due = 150, rating = 2)).list(0).first())
        assertEquals(train, catalog(Memory("w", due = 150, rating = 3)).list(0).first())
    }

    @Test
    fun learnerSpeechWinsEqualMatchesAndKeepsPartnerFallback() {
        val partnerLine = reply.copy(mine = false)
        val partner = train.copy(lines = listOf(partnerLine))
        val both = morning.copy(lines = listOf(partnerLine, reply))
        for (memory in listOf(Memory("w", due = 100, rating = 3), Memory("w", due = 150, rating = 2))) {
            val catalog = PracticeCatalog(state.copy(practices = listOf(partner, both), words = listOf(word.copy(memory = memory))))
            assertEquals(listOf(both, partner), catalog.list(0))
            assertEquals(reply, catalog.suggestions.getValue(both.id).example)
            assertEquals(partnerLine, catalog.suggestions.getValue(partner.id).example)
            assertTrue(catalog.suggestions.getValue(both.id).learnerSpeech)
        }
    }

    @Test
    fun hardLearnerSpeechWinsOverUngradedOrDueDistractors() {
        val otherUsage = usage.copy(lemma = "leave", sense = "depart")
        val partner = train.copy(lines = listOf(reply.copy(mine = false)))
        val learner = morning.copy(lines = listOf(reply.copy(uses = listOf(otherUsage))))
        val words = listOf(
            word.copy(memory = Memory("w", due = 100, rating = 3)),
            word.copy(id = "other", lemma = "leave", sense = "depart", memory = Memory("other", due = 150, rating = 2)),
        )
        val distractors = (1..4).map { partner.copy(id = "partner$it", createdAt = 100L + it) }
        val mixed = learner.copy(lines = listOf(reply.copy(mine = false), reply.copy(uses = listOf(otherUsage))))
        val catalog = PracticeCatalog(state.copy(practices = distractors + mixed, words = words))
        assertEquals(mixed, catalog.list(0).first())
        assertEquals(mixed.lines[1], catalog.suggestions.getValue(mixed.id).example)
        val ungraded = listOf(words.first().copy(memory = null), words.last())
        assertEquals(mixed, PracticeCatalog(state.copy(practices = distractors + mixed, words = ungraded)).list(0).first())
    }

    @Test
    fun coldStartExampleContainsItsDisplayedExpression() {
        val suggestion = PracticeCatalog(state).suggestions.getValue(morning.id)
        assertEquals(reply, suggestion.example)
        assertEquals(usage.lemma, suggestion.exampleKeyword)
        assertEquals(0, suggestion.score)
    }

    @Test
    fun otherSensesAndLanguagesDoNotBoostMatches() {
        val words = listOf(word.copy(sense = "organize"), word.copy(lang = "ja"))
        assertEquals(train, PracticeCatalog(state.copy(words = words)).list(0).first())
    }

    @Test
    fun sharedTagsCarryInterestAcrossCategories() {
        val prior = train.copy(id = "prior", category = "업무", tags = listOf("아침"))
        val relevant = morning.copy(tags = listOf("아침"))
        val catalog = PracticeCatalog(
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
        val catalog = PracticeCatalog(state.copy(progress = progress, events = events))
        assertTrue(catalog.fresh.isEmpty())
        assertEquals(listOf(train, morning), catalog.list(1))
        assertEquals("2026-12-05", catalog.lastDay(train))
    }

    @Test
    fun searchIncludesTranslationLemmaAndContextMeaning() {
        val catalog = PracticeCatalog(state)
        for (query in listOf(" just GOT ", "방금", "GET UP", "일어나다")) {
            assertEquals(query, listOf(PracticeMatch(morning, reply, 1)), catalog.search(query))
        }
        assertEquals(PracticeMatch(morning, morning.lines.first()), catalog.search("늦잠").single())
        assertTrue(catalog.search(" ").first().lineIndex == null)
        assertEquals(listOf(train, morning), catalog.search(" ").map { it.practice })
        assertTrue(catalog.search("知らない").isEmpty())
    }
}
