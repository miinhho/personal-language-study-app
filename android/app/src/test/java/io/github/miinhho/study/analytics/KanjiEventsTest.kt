package io.github.miinhho.study.analytics

import android.app.Application
import androidx.room.Room
import io.github.miinhho.study.StudyWrites
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.Event
import io.github.miinhho.study.navigation.Glyph
import java.io.File
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.supervisorScope
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class KanjiEventsTest {
    @Test fun sameExposureSurvivesDetailNavigationWithoutChangingBackStackIdentity() {
        val visit = UxContext("ja", Ux.id(), 0) { _, _ -> }
        val exposure = KanjiExposure(visit, KanjiOrigin.Practice)
        val glyph = Glyph("辺").also { it.attribution = exposure.attribution }
        val restored = Json.decodeFromString<Glyph>(Json.encodeToString(glyph))
        assertEquals(Glyph("辺"), restored)
        assertEquals(exposure.attribution, restored.attribution)
    }

    @Test fun directAndDetailResultsReflectTheTransactionEvenWithoutCollectingTheWord() = runBlocking {
        val fixture = Json.decodeFromString<Event>(File("../../contracts/collect-kanji.json").readText())
        val source = requireNotNull(fixture.source)
        val kanji = requireNotNull(fixture.kanji)
        val events = mutableListOf<StudyEvent>()
        val visit = UxContext("ja", Ux.id(), 0) { _, event -> events.add(event) }
        val origin = KanjiOrigin.Grammar
        val exposure = KanjiExposure(visit, origin)
        val db = Room.inMemoryDatabaseBuilder(RuntimeEnvironment.getApplication(), StudyDatabase::class.java).build()
        try {
            supervisorScope {
                val writes = StudyWrites(StudyRepository(db), this) {}
                exposure.visible()
                exposure.visible()
                exposure.detail(true)
                val id = writes.collectKanji(source, kanji.glyph, kanji.meaning, exposure, detail = true)
                assertEquals(id, writes.collectKanji(source, kanji.glyph, kanji.meaning, exposure, detail = false))
                assertTrue(runCatching { writes.collectKanji(source, "本", "근본 본", exposure, detail = false) }.isFailure)
            }
        } finally {
            db.close()
        }
        assertEquals(listOf(
            KanjiEvent.Shown(origin),
            KanjiEvent.Detail(origin, true),
            KanjiEvent.Result(origin, true, CollectionOutcome.NewWord),
            KanjiEvent.Result(origin, false, CollectionOutcome.Duplicate),
            KanjiEvent.Result(origin, false, CollectionOutcome.Error),
        ), events)
        for (event in events) {
            val (name, fields) = event.payload()
            val props = eventProperties(visit, fields)
            assertEquals(props, safeFields(name, props + ("glyph" to kanji.glyph)))
        }
    }
}
