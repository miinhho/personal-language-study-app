package io.github.miinhho.study

import android.app.Application
import com.google.firebase.firestore.FirebaseFirestoreException
import java.io.IOException
import kotlinx.coroutines.CancellationException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(application = Application::class, sdk = [35])
class DiagnosticsTest {
    @Test fun preservesFailureLocationWithoutReportingOriginalData() {
        val captured = mutableListOf<Exception>()
        val reporter = Diagnostics { captured.add(it) }
        val error = IllegalArgumentException("private lesson", IOException("private path"))
        error.addSuppressed(IllegalStateException("private token"))
        reporter.report(Incident.COLLECT, error)

        val received = captured.single()
        assertEquals("COLLECT java.lang.IllegalArgumentException", received.message)
        assertTrue(received.stackTrace.contentEquals(error.stackTrace))
        assertNull(received.cause)
        assertTrue(received.suppressed.isEmpty())
        assertFalse(received.stackTraceToString().contains("private"))
    }

    @Test fun networkRetriesAndCancellationAreNotStorageOrPermissionFailures() {
        val reports = mutableListOf<String?>()
        val reporter = Diagnostics { reports.add(it.message) }
        reporter.report(Incident.COLLECT, CancellationException())
        reporter.report(Incident.SYNC, IllegalStateException(IOException()))
        reporter.report(Incident.SYNC, FirebaseFirestoreException("offline", FirebaseFirestoreException.Code.UNAVAILABLE))
        reporter.report(Incident.WRITE, IOException())
        reporter.report(Incident.SYNC, FirebaseFirestoreException("private", FirebaseFirestoreException.Code.PERMISSION_DENIED))
        assertEquals(listOf("WRITE java.io.IOException", "SYNC Firestore PERMISSION_DENIED"), reports)
    }

    @Test fun diagnosticFailureDoesNotEscapeOrBlockLaterReports() {
        var attempts = 0
        val reporter = Diagnostics { if (++attempts == 1) error("SDK not ready") }
        reporter.report(Incident.SPEECH)
        reporter.report(Incident.SPEECH)
        assertEquals(2, attempts)
    }
}
