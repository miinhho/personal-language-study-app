package io.github.miinhho.study

import androidx.datastore.preferences.core.emptyPreferences
import androidx.datastore.preferences.core.preferencesOf
import androidx.datastore.preferences.core.stringPreferencesKey
import java.io.IOException
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

class StudyViewModelTest {
    @Test fun settingsRecoverInTheSameSubscriptionAndKeepTheLastSuccessfulRead() = runBlocking {
        val language = stringPreferencesKey("language")
        val japanese = stringPreferencesKey("ja")
        val switched = preferencesOf(language to "ja")
        val faster = preferencesOf(language to "ja", japanese to """{"speed":1.2}""")
        var reads = 0
        val updates = flow {
            when (++reads) {
                1 -> throw IOException()
                2 -> {
                    emit(switched)
                    throw IOException()
                }
                else -> emit(faster)
            }
        }.retryReads().toList()
        assertEquals(listOf(emptyPreferences(), switched, faster), updates)
    }
}
