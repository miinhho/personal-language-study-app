package io.github.miinhho.study.sync

import io.github.miinhho.study.data.StudyRepository
import io.github.miinhho.study.data.TransferBatch
import java.util.concurrent.TimeUnit

internal class PCRecoveryPending : Exception()

internal interface BatchRelay {
    suspend fun activate(): Boolean
    suspend fun receive(repository: StudyRepository): Boolean
    suspend fun recover(repository: StudyRepository): Boolean
    suspend fun receipts(stream: String, accept: suspend (Long, String) -> Boolean): Boolean
    // True means an earlier attempt already received the PC's matching receipt.
    suspend fun publish(batch: TransferBatch): Boolean
    suspend fun removeReceipt(batch: TransferBatch): Boolean
}

internal suspend fun publishBatches(
    repository: StudyRepository,
    relay: BatchRelay,
    onlyNew: Boolean,
    now: Long = System.currentTimeMillis(),
): Boolean {
    val store = repository.batches
    store.seal()
    var valid = true
    if (!onlyNew) {
        if (relay.recover(repository)) throw PCRecoveryPending()
        if (store.awaiting()) {
            val (stream, _) = store.baseline()
            valid = relay.receipts(stream, store::confirm)
        }
    }

    // A missing ACK is not success. If it expired while the phone was away,
    // publishing the original immutable bytes prompts the PC to acknowledge again.
    val retryBefore = if (onlyNew) 0L else now - TimeUnit.DAYS.toMillis(7)
    var after = 0L
    while (true) {
        val batch = store.nextUnsent(after, retryBefore) ?: break
        after = batch.batchNo
        val confirmed = try {
            relay.publish(batch)
        } catch (_: IllegalArgumentException) {
            valid = false
            continue
        }
        // Only full checks have established that PC recovery is inactive.
        if (confirmed && !onlyNew) {
            if (!store.confirm(after, batch.digest)) valid = false
        } else {
            store.published(after, now)
        }
    }

    if (onlyNew) return valid
    // Room commits receipt and cleanup intent together. Failure here leaves the
    // intent in place; it cannot cause a completed batch to be uploaded again.
    while (true) {
        val batch = store.nextCleanup() ?: break
        if (!relay.removeReceipt(batch)) return false
        store.cleaned(batch.batchNo)
    }
    return valid
}
