package io.github.miinhho.study.data

import androidx.room.InvalidationTracker
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * A change retires a value, even when no screen is reading it. Only a reader
 * executes SQL, and concurrent readers of the same revision share that work.
 * A foreground session ends on stop or language change.
 */
internal class ForegroundReads(private val scope: CoroutineScope, private val tracker: InvalidationTracker) {
    private class Session(val lang: String)
    private val active = MutableStateFlow<Session?>(null)

    fun start(lang: String) { active.value = Session(lang) }
    fun stop() { active.value = null }

    private class Revision<T : Any>(val session: Session, val failure: Throwable? = null) {
        private val lock = Mutex()
        private var cached: T? = null

        suspend fun read(source: Flow<T>): T = lock.withLock {
            cached ?: source.first().also { cached = it }
        }
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    fun <T : Any> reuse(source: Flow<T>, lang: String?, vararg tables: String): Flow<T> {
        val revisions = active.flatMapLatest { session ->
            if (session == null || (lang != null && lang != session.lang)) flowOf(null)
            else tracker.createFlow(*tables)
                .map { Revision<T>(session) }
                .catch { emit(Revision(session, it)) }
        }.flowOn(Dispatchers.Default).stateIn(scope, SharingStarted.Lazily, null)

        return revisions.transformLatest { revision ->
            if (revision == null || revision.session !== active.value) return@transformLatest
            revision.failure?.let { throw it }
            val value = revision.read(source)
            if (revision.session === active.value && revisions.value === revision) emit(value)
        }.distinctUntilChanged().flowOn(Dispatchers.Default)
    }
}
