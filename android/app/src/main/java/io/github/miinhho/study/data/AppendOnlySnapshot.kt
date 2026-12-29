package io.github.miinhho.study.data

import androidx.annotation.VisibleForTesting
import java.lang.ref.WeakReference
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** One in-memory cursor for an immutable, append-only table within this database instance. */
internal class AppendOnlySnapshot<T>(
    private val timestamp: (T) -> Long,
    private val read: suspend (after: Long, through: Long) -> List<T>,
) {
    private val mutex = Mutex()
    private var cursor = 0L
    // Collectors keep their last emitted list alive. After the last screen lets
    // go, GC can reclaim all decoded payloads without disposing the repository.
    private var cached = WeakReference(emptyList<T>())

    @VisibleForTesting
    suspend fun evict() = mutex.withLock { cached.clear() }

    fun observe(lastRow: Flow<Long>): Flow<List<T>> = lastRow.distinctUntilChanged()
        .map { through ->
            mutex.withLock {
                // A delayed collector must not rewind the cursor, even if the
                // cached list was reclaimed and we need to rebuild it from disk.
                val end = maxOf(cursor, through)
                val previous = cached.get()
                val start = if (previous == null) 0L else cursor
                val rows = previous.orEmpty()
                if (end <= start) return@withLock rows
                val additions = read(start, end)
                val next = if (additions.isEmpty()) rows else prepend(rows, additions)
                cached = WeakReference(next)
                cursor = end
                next
            }
        }
        .distinctUntilChanged { old, new -> old === new }
        .flowOn(Dispatchers.Default)

    private fun prepend(rows: List<T>, additions: List<T>): List<T> = buildList(additions.size + rows.size) {
        addAll(additions)
        addAll(rows)
        // Row IDs break timestamp ties. The DAO supplies newest rows first and
        // stable sorting keeps that order even for late or batched arrivals.
        if (additions.size > 1 || (rows.isNotEmpty() && timestamp(additions.first()) < timestamp(rows.first()))) {
            sortByDescending(timestamp)
        }
    }
}
