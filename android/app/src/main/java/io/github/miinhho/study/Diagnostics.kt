package io.github.miinhho.study

import com.google.firebase.FirebaseNetworkException
import com.google.firebase.firestore.FirebaseFirestoreException
import java.io.IOException
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.CancellationException

internal enum class Incident {
    READ, WRITE, COLLECT, SPEECH, SYNC, INVALID_DELIVERY, OVERSIZED_EVENT,
}

internal class Diagnostics(private val send: ((Exception) -> Unit)?) {
    // A stuck document or unavailable engine can fail on every retry. Keep
    // one report per operation and error type during this process lifetime.
    private val reported = ConcurrentHashMap.newKeySet<String>()

    fun report(incident: Incident, error: Exception? = null) {
        if (send == null || error is CancellationException) return
        if (incident == Incident.SYNC && error != null && transientNetworkFailure(error)) return
        val type = when (error) {
            null -> incident.name
            is FirebaseFirestoreException -> "${incident.name} Firestore ${error.code.name}"
            else -> "${incident.name} ${error.javaClass.name}"
        }
        if (!reported.add(type)) return
        try {
            // Original messages, causes and suppressed exceptions can contain
            // account details or an entire serialized practice.
            val safe = Exception(type)
            if (error != null) safe.stackTrace = error.stackTrace
            send(safe)
        } catch (_: Exception) {
            // Diagnostics must not change the user's recovery path.
            reported.remove(type)
        }
    }

    private fun transientNetworkFailure(error: Exception): Boolean =
        generateSequence<Throwable>(error) { it.cause }.take(8).any {
            when (it) {
                is IOException, is FirebaseNetworkException, is CancellationException -> true
                is FirebaseFirestoreException -> when (it.code) {
                    FirebaseFirestoreException.Code.UNAVAILABLE,
                    FirebaseFirestoreException.Code.CANCELLED,
                    FirebaseFirestoreException.Code.DEADLINE_EXCEEDED,
                    FirebaseFirestoreException.Code.ABORTED -> true
                    else -> false
                }
                else -> false
            }
        }
}
