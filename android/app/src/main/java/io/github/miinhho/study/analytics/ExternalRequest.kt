package io.github.miinhho.study.analytics

import android.os.SystemClock
import com.google.android.gms.tasks.Task
import com.google.firebase.firestore.FirebaseFirestoreException
import java.net.SocketTimeoutException
import java.util.concurrent.TimeoutException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.tasks.await

internal enum class Operation {
    AUTH, TOPIC_SUBSCRIBE, SYNC_SETUP,
    PRACTICE_LIST, PRACTICE_DOWNLOAD, PRACTICE_ACK,
    RECORD_UPLOAD, RECEIPT_LIST, RECEIPT_DELETE,
    RESTORE_REQUEST, RESTORE_DOWNLOAD, RESTORE_FINISH,
    RECOVERY_CHECK, RECOVERY_UPLOAD, RECOVERY_CONFIRM,
}

internal data class ExternalRequest(val operation: Operation, val durationMs: Long, val result: String) : StudyEvent

// Snapshot consent before waiting. The normal analytics epoch also rejects a late completion after opt-out.
internal class RequestTimer(
    private val operation: Operation,
    private val context: UxContext,
    private val clock: () -> Long = SystemClock::elapsedRealtime,
) {
    private val start = clock()

    fun finish(error: Exception?) {
        val result = when {
            error == null -> "success"
            error is TimeoutCancellationException || error is SocketTimeoutException || error is TimeoutException ||
                error is FirebaseFirestoreException && error.code == FirebaseFirestoreException.Code.DEADLINE_EXCEEDED -> "timeout"
            error is CancellationException -> return
            else -> "error"
        }
        context.emit(ExternalRequest(operation, clock() - start, result))
    }
}

internal fun Operation.timer() = Ux.visit("", "")?.let { RequestTimer(this, it) }

internal suspend fun <T> Task<T>.awaitResponse(operation: Operation): T {
    val timer = operation.timer() ?: return await()
    val value = try {
        await()
    } catch (error: Exception) {
        timer.finish(error)
        throw error
    }
    timer.finish(null)
    return value
}
