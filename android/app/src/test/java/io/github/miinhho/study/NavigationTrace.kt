package io.github.miinhho.study

import androidx.compose.runtime.Composer
import androidx.compose.runtime.CompositionTracer
import androidx.compose.runtime.InternalComposeTracingApi
import java.util.concurrent.ConcurrentLinkedQueue

// Diagnostic counts include first composition. Compare each step separately, not
// frame timings or global counts across different compiler/runtime versions.
@OptIn(InternalComposeTracingApi::class)
internal class NavigationTrace : CompositionTracer, AutoCloseable {
    private val calls = ConcurrentLinkedQueue<String>()
    init { Composer.setTracer(this) }
    override fun close() = Composer.setTracer(null)
    override fun isTraceInProgress() = true
    override fun traceEventEnd() = Unit

    override fun traceEventStart(key: Int, dirty1: Int, dirty2: Int, info: String) {
        if (info.startsWith("io.github.miinhho.study.")) {
            val function = info.substringBefore(" (").substringAfterLast('.')
            if (!function.startsWith("<")) calls.add(function)
        }
    }

    fun drain() = calls.groupingBy { it }.eachCount().also { calls.clear() }
}
