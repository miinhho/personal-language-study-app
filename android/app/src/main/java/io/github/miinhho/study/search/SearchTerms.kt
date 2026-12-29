package io.github.miinhho.study.search

import kotlinx.coroutines.FlowPreview
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

// Coalesce text edits, including intermediate IME input. Clearing restores the list immediately.
@OptIn(FlowPreview::class)
internal fun Flow<String>.searchTerms(): Flow<String> =
    map { it.trim() }.distinctUntilChanged().debounce { if (it.isEmpty()) 0L else 150L }
