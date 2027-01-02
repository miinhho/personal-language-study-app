package io.github.miinhho.study.grammar

import io.github.miinhho.study.textbook.grammarPractice
import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.expression.tapSource
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class GrammarCollectionTest {
    @Test
    fun savingAnInflectedVerbKeepsTheExampleOutOfDialogueLists() = runBlocking {
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        try {
            val repository = StudyRepository(db)
            val lesson = requireNotNull(grammarPractice("grammar_permission_v1"))
            val source = requireNotNull(lesson.tapSource(0, 2))
            repository.log(lesson.id, "lookup", 0, source)
            val id = repository.collect(source)
            val queries = StudyRepository(db).queries
            assertTrue(queries.practices("ja").first().isEmpty())
            val word = queries.words("ja").first().single()
            assertEquals("開ける", word.lemma)
            assertEquals("開けて", source.usage.surface)
            assertEquals("열다", source.usage.baseMeaning)
            assertEquals(source, word.original)
            assertEquals(id, queries.wordSummaries("ja").first().single().id)
            val original = queries.sourcePractices("ja").first().single()
            assertEquals(lesson, original)
            assertEquals("窓を開けてもいいですか？", original.lines[source.line].text)
        } finally {
            db.close()
        }
    }
}
