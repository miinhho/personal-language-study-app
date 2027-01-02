package io.github.miinhho.study.arrange

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.expression.tapSource
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.textbook.grammarPractice
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Piece
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Study
import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.model.StudyLine
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class SentenceQueueTest {
    private val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
    private val local = StudyRepository(db)
    private val queries = local.queries

    @After fun close() = db.close()

    @Test fun unfinishedExamplesShareOneGradeWithWordReview() = runBlocking {
        val use = Usage(0, 4, "Wait", "wait", "pause", "기다려")
        suspend fun save(id: String, text: String, vararg pieces: Piece): String {
            val practice = Practice(id, "en", "버스", "이동", "출발", 1L, listOf(
                Line(false, text, "기다려.", listOf(use)), Line(true, "Okay.", "응.", emptyList()),
            ), study = Study(listOf(
                StudyLine(listOf(StudyItem(0, 4, use.sense, "기다리다")), emptyList(), emptyList(), pieces.toList()),
                StudyLine(emptyList(), emptyList(), emptyList()),
            )))
            local.receive(practice)
            return local.collect(Source(id, 0, use))
        }
        val id = save("short", "Wait!")
        suspend fun count() = queries.sentenceReviewCount("en", flowOf(System.currentTimeMillis())).first()
        assertNull(count())
        assertEquals(id, save("long", "Wait for me.", Piece(0, 4), Piece(5, 12)))
        assertEquals(id, save("another", "Wait here.", Piece(0, 4), Piece(5, 10)))
        assertEquals(1, count())
        assertEquals("long", queries.sentenceDeck("en").first().getValue(id).source.practiceId)
        assertTrue(queries.progress("en").first().isEmpty())
        val memory = requireNotNull(queries.wordById("en", id).first()?.memory)
        assertEquals(StudyRepository.GradeResult.SAVED, local.grade(id, 4, memory))
        assertEquals(StudyRepository.GradeResult.STALE, local.grade(id, 4, memory))
        assertEquals(0, count())
        val schedule = queries.reviewSchedule("en").first().single()
        assertFalse(schedule.canStudy(System.currentTimeMillis()))
        assertEquals(1, queries.sentenceReviewCount("en", flowOf(schedule.reviewAt)).first())
        val event = queries.events("en").first().single { it.kind == "grade" }
        assertEquals(id, event.wordId)
        assertEquals("recognition", event.direction)
    }

    @Test fun textbookUsesItsOwnExampleWithoutUnrelatedPreviousLineOrKanjiCards() = runBlocking {
        val lesson = requireNotNull(grammarPractice("grammar_permission_v1"))
        val source = requireNotNull(lesson.tapSource(0, 2))
        val id = local.collect(source)
        local.collectKanji(source, "開", "열 개")
        val deck = queries.sentenceDeck("ja").first()
        assertEquals(setOf(id), deck.keys)
        assertEquals(source, deck.getValue(id).source)
        assertNull(deck.getValue(id).previous)
        assertTrue(queries.sentenceDeck("en").first().isEmpty())
    }
}
