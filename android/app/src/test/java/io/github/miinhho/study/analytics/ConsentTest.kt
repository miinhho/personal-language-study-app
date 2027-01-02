package io.github.miinhho.study.analytics

import android.app.Application
import android.content.SharedPreferences
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.room.Room
import io.github.miinhho.study.StudyWrites
import io.github.miinhho.study.data.StudyDatabase
import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Source
import java.io.File
import java.util.Date
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ConsentTest {
    @get:Rule val ui = createComposeRule()

    private val app get() = RuntimeEnvironment.getApplication()
    private val sent = mutableListOf<Pair<String, StudyEvent>>()
    private val installations = mutableMapOf<String, () -> Boolean>()
    private var broken = false
    private val analytics = AnalyticsConsent(true, CoroutineScope(Dispatchers.Unconfined)) { _, installation, active ->
        installations[installation] = active
        object : StudyTransport {
            override fun capture(context: UxContext, event: StudyEvent, at: Date) {
                if (broken) error("offline")
                sent.add(context.visitId to event)
            }

            override fun revoke() = Unit
        }
    }

    @Test fun failedDiskWriteOnRevocationStopsCaptureAndAllowsRetry() {
        val store = app.getSharedPreferences("study_analytics", 0)
        var writable = true
        val preferences = object : SharedPreferences by store {
            override fun edit(): SharedPreferences.Editor {
                val editor = store.edit()
                return object : SharedPreferences.Editor by editor {
                    override fun commit() = writable && editor.commit()
                }
            }
        }
        val application = object : Application() {
            override fun getCacheDir(): File = app.cacheDir
            override fun getSharedPreferences(name: String, mode: Int) = preferences
        }
        analytics.initialize(application)
        analytics.setEnabled(true)
        assertTrue(analytics.enabled.value)
        writable = false
        analytics.setEnabled(false)
        assertTrue(analytics.failed.value)
        assertFalse(analytics.enabled.value)
        assertNull(analytics.visit("en", analytics.id()))
        assertTrue(store.contains("installation"))
        writable = true
        analytics.setEnabled(false)
        assertFalse(analytics.failed.value)
        assertFalse(store.contains("installation"))
    }

    @Test fun unavailableBuildAndFailedSetupNeverIssueVisits() {
        val worker = CoroutineScope(Dispatchers.Unconfined)
        var attempts = 0
        for (available in listOf(false, true)) {
            val consent = AnalyticsConsent(available, worker) { _, _, _ ->
                attempts++
                error("cannot open")
            }
            consent.initialize(app)
            consent.setEnabled(true)
            assertEquals(available, consent.failed.value)
            assertNull(consent.visit("en", consent.id()))
            assertNull(app.getSharedPreferences("study_analytics", 0).getString("installation", null))
        }
        assertEquals(1, attempts)
    }

    @Test fun restartKeepsPendingEventsOnlyForTheConsentingInstallation() {
        val installation = analytics.id()
        app.getSharedPreferences("study_analytics", 0).edit().putString("installation", installation).commit()
        val current = app.cacheDir.resolve("study-analytics/$installation/token/queued.event")
        val stale = app.cacheDir.resolve("study-analytics/${analytics.id()}")
        stale.mkdirs()
        current.parentFile!!.mkdirs()
        current.writeText("offline")
        analytics.initialize(app)
        assertTrue(analytics.enabled.value)
        assertEquals(setOf(installation), installations.keys)
        assertEquals("offline", current.readText())
        assertFalse(stale.exists())
    }

    @Test fun returningToTheSameDestinationDoesNotAnnounceAnotherVisit() {
        analytics.initialize(app)
        analytics.setEnabled(true)
        var visible by mutableStateOf(true)
        var active by mutableStateOf(false)
        var current: UxContext? = null
        ui.setContent {
            val state = rememberSaveableStateHolder()
            if (visible) state.SaveableStateProvider("destination") {
                current = studyVisit("ja", VisitStart.Review, active, analytics)
            }
        }
        ui.runOnIdle {
            assertTrue(sent.isEmpty())
            active = true
        }
        val first = ui.runOnIdle { requireNotNull(current).visitId }
        ui.runOnIdle { visible = false }
        ui.runOnIdle { visible = true }
        ui.runOnIdle {
            assertEquals(first, current?.visitId)
            assertEquals(listOf(first to VisitStart.Review), sent)
        }
    }

    @Test fun completionRequiresAnObservedStartAndIsNotRepeatedAfterBackNavigation() {
        analytics.initialize(app)
        analytics.setEnabled(true)
        var visible by mutableStateOf(true)
        var hasCard by mutableStateOf(false)
        val completion = ReviewCompleted(VisitStart.Sentence)
        ui.setContent {
            val state = rememberSaveableStateHolder()
            if (visible) state.SaveableStateProvider("review") {
                studyVisit("en", VisitStart.Sentence, hasCard, analytics, if (hasCard) null else completion)
            }
        }
        ui.runOnIdle {
            assertTrue(sent.isEmpty())
            hasCard = true
        }
        ui.runOnIdle { hasCard = false }
        ui.runOnIdle { visible = false }
        ui.runOnIdle { visible = true }
        ui.runOnIdle {
            val id = sent.first().first
            assertEquals(listOf(id to VisitStart.Sentence, id to completion), sent)
        }
    }

    @Test fun revokingBeforeTheWriteRunsDoesNotMoveItsResultToTheNextInstallation() = runBlocking {
        analytics.initialize(app)
        assertNull(analytics.visit("ja", analytics.id()))
        assertTrue(installations.isEmpty())
        analytics.setEnabled(true)
        val old = requireNotNull(analytics.visit("ja", analytics.id()))
        val installation = installations.keys.single()
        val file = app.cacheDir.resolve("study-analytics/$installation/pending")
        file.parentFile!!.mkdirs()
        file.writeText("queued")
        val practice = Json.decodeFromString<Practice>(File("../../contracts/practice-ja.json").readText())
        val source = Source(practice.id, 0, practice.lines.first().uses.first())
        val db = Room.inMemoryDatabaseBuilder(app, StudyDatabase::class.java).build()
        try {
            val repository = StudyRepository(db)
            repository.receive(practice)
            val writes = StudyWrites(repository, this) {}
            // collect submits to this runBlocking queue. Revoke before yielding to that write.
            val pending = async(start = CoroutineStart.UNDISPATCHED) { writes.collect(source, old) }
            analytics.setEnabled(false)
            assertFalse(file.exists())
            assertNull(app.getSharedPreferences("study_analytics", 0).getString("installation", null))
            analytics.setEnabled(true)
            assertEquals(2, installations.size)
            assertFalse(installations.getValue(installation)())
            val id = pending.await()
            assertEquals(listOf(source), repository.pending().filter { it.kind == "collect" }.map { it.source })
            assertTrue(sent.isEmpty())
            val visit = requireNotNull(analytics.visit("ja", analytics.id()))
            broken = true
            assertEquals(id, writes.collect(source, visit))
            broken = false
            assertEquals(id, writes.collect(source, visit))
            assertEquals(listOf(visit.visitId to Collected(CollectionOutcome.Duplicate, "practice", "word")), sent)
        } finally {
            db.close()
        }
    }
}
