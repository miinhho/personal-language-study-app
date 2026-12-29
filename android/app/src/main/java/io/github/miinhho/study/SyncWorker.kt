package io.github.miinhho.study

import android.content.Context
import androidx.work.CoroutineWorker
import androidx.work.WorkerParameters
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import io.github.miinhho.study.sync.Sync

class SyncWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    companion object {
        const val RESTORE_POLL = "restore-poll"
        const val ONLY_NEW = "only-new-events"
    }

    override suspend fun doWork(): Result =
        if (Sync.run(
                applicationContext as StudyApplication,
                onlyNew = inputData.getBoolean(ONLY_NEW, false),
                poll = inputData.getBoolean(RESTORE_POLL, false),
            )
        ) {
            Result.success()
        } else {
            Result.retry()
        }
}

class StudyMessagingService : FirebaseMessagingService() {
    override fun onNewToken(token: String) = Sync.refreshTopic()
    override fun onMessageReceived(message: RemoteMessage) = Sync.schedule(this)
    override fun onDeletedMessages() = Sync.schedule(this)
}
