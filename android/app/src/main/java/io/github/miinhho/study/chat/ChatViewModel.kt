package io.github.miinhho.study.chat

import androidx.lifecycle.ViewModel
import io.github.miinhho.study.data.StudyQueries
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Word
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine

internal data class ChatUiState(
    val practice: Practice?,
    val progress: Progress?,
    val settings: Settings,
)

internal class ChatViewModel(
    private val lang: String,
    id: String,
    private val data: StudyQueries,
    settings: Flow<Settings>,
) : ViewModel() {
    val state: Flow<ChatUiState> = combine(
        data.practice(lang, id),
        data.progressForPractice(lang, id),
        settings,
        ::ChatUiState,
    )

    fun observeWord(source: Source): Flow<Word?> = data.word(lang, source.usage.lemma, source.usage.sense)
}
