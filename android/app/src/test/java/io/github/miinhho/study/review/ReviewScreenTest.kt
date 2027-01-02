package io.github.miinhho.study.review

import android.app.Application
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasProgressBarRangeInfo
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTouchInput
import androidx.lifecycle.SavedStateHandle
import io.github.miinhho.study.expression.rangeSource
import io.github.miinhho.study.data.WordSummary
import io.github.miinhho.study.model.Folder
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Memory
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.ReviewPhase
import io.github.miinhho.study.model.ReviewScheduler
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.model.currentPhase
import io.github.miinhho.study.model.reviewAt
import io.github.miinhho.study.ui.StudyTheme
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.map
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ReviewScreenTest {
    @get:Rule
    val ui = createComposeRule()

    private fun englishWord(id: String, lemma: String, meaning: String, at: Long = 1L): Word {
        val use = Usage(0, lemma.length, lemma, lemma, id, meaning, baseMeaning = meaning)
        return Word(id, "en", lemma, id, meaning, at, "1970-01-01", listOf(Source("p", 0, use)))
    }

    private class Library(
        val lang: String,
        val now: Long,
        words: List<Word>,
        folders: List<Folder> = emptyList(),
        private val practices: List<Practice> = emptyList(),
    ) {
        val collection = MutableStateFlow(words)
        val ticks = MutableStateFlow(now)
        val groups = MutableStateFlow(folders)
        val examples = MutableStateFlow(ReviewExamples(practices, emptyMap()))
        val lookups = mutableListOf<String>()

        @Composable
        fun Screen(
            folderId: String? = null,
            handle: SavedStateHandle? = null,
            back: () -> Unit = {},
            open: (String, Int) -> Unit = { _, _ -> },
            showWord: (String) -> Unit = {},
            grade: (String, Int) -> Unit = { _, _ -> },
        ) {
            val session = remember(folderId, handle) {
                ReviewSession(handle ?: SavedStateHandle())
            }
            val cards = remember(session) {
                session.observe(
                    summaries = combine(collection, groups) { words, folders ->
                        val members = folders.find { it.id == folderId }?.wordIds.orEmpty()
                        words.filter { it.lang == lang && (folderId == null || it.id in members) }.map {
                            WordSummary(it.id, it.day, it.reviewAt, it.memory?.currentPhase ?: ReviewPhase.NEW, it.memory?.lastReview)
                        }
                    },
                    wordById = { id -> collection.map { words -> words.find { it.id == id } } },
                    practiceById = { id ->
                        lookups.add(id)
                        practices.find { it.id == id }
                    },
                    examples = examples,
                    clock = ticks,
                    settings = flowOf(Settings(reduceMotion = true)),
                )
            }
            val state by cards.collectAsState(initial = null)
            state?.let { ReviewScreen(it, session::reveal, back, open, { memory, rating -> grade(memory.wordId, rating) }, showWord) }
        }
    }

    @Test
    fun onlyAnswerButtonRevealsMeaning() {
        val word = englishWord("w", "wait", "기다리다")
        val library = Library("en", 100L, listOf(word))
        ui.setContent { StudyTheme("en") { library.Screen() } }

        ui.onNode(hasScrollAction()).performTouchInput { click(percentOffset(.1f, .1f)) }
        ui.onNodeWithText(word.meaning).assertDoesNotExist()
        ui.onNodeWithText(word.lemma).performTouchInput { click() }
        ui.onNodeWithText(word.meaning).assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText(word.meaning).assertIsDisplayed()
    }

    @Test
    fun learnerExampleOpensExactLineWithoutGrading() {
        val usage = Usage(0, 4, "Wait", "wait", "pause", "기다리다")
        val line = Line(true, "Wait here.", "여기서 기다려.", listOf(usage))
        val original = Practice("original", "en", "원문", "일상", "기다리기", 1L, listOf(line.copy(mine = false)))
        val other = original.copy(id = "other", lines = listOf(line.copy(mine = false), line))
        val word = Word("w", "en", "wait", "pause", "기다리다", 1L, "1970-01-01", listOf(Source("original", 0, usage)))
        val library = Library("en", 100L, listOf(word), practices = listOf(original, other))
        val actions = mutableListOf<String>()
        ui.setContent {
            StudyTheme("en") {
                library.Screen(
                    open = { id, index -> actions.add("open $id $index") },
                    grade = { _, _ -> actions.add("grade") },
                )
            }
        }
        ui.runOnIdle {
            assertEquals(0, library.examples.subscriptionCount.value)
            assertEquals(emptyList<String>(), library.lookups)
        }
        ui.onNodeWithText("읽는 법").assertDoesNotExist()
        ui.onNodeWithText("내 대사 보기").assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        ui.runOnIdle { assertEquals(1, library.examples.subscriptionCount.value) }
        ui.onNodeWithText("내 대사 보기").assertDoesNotExist()
        ui.runOnIdle {
            library.examples.value = ReviewExamples(listOf(original, other), mapOf("other" to Progress("other", firstAt = 2L)))
        }
        ui.onNodeWithText("내 대사 보기").performScrollTo().performClick()
        ui.runOnIdle { assertEquals(listOf("open other 1"), actions) }
    }

    @Test
    fun newCollectionDoesNotDisplaceAnOverdueReviewAndFolderChangesDoNotCountAsGrades() {
        val memory = ReviewScheduler.grade(Memory("old"), 1, 1L)
        val overdue = englishWord("old", "wait", "기다리다").copy(memory = memory)
        val fresh = englishWord("new", "leave", "떠나다", memory.due + 1).copy(memory = Memory("new"))
        val folder = Folder("f", "Travel", setOf("new", "old"))
        val library = Library("en", fresh.collectedAt, listOf(fresh, overdue), listOf(folder))
        var scope by mutableStateOf<String?>(null)
        ui.setContent {
            StudyTheme("en") {
                library.Screen(scope)
            }
        }
        ui.onNodeWithText("wait").assertExists()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText("기다리다").assertExists()
        ui.runOnIdle { scope = folder.id }
        ui.onNodeWithText("기다리다").assertDoesNotExist()
        ui.runOnIdle { library.groups.value = listOf(folder.copy(wordIds = setOf("new"))) }
        ui.onNodeWithText("leave").assertExists()
        ui.runOnIdle { library.groups.value = emptyList() }
        ui.onNodeWithText("지금 복습할 표현이 없어요.").assertExists()
        ui.onNodeWithText("복습 완료").assertDoesNotExist()
    }

    @Test
    fun failingEveryCardRotatesThroughHiddenPromptsWithoutCompleting() {
        val first = englishWord("a", "wait", "기다리다")
        val second = englishWord("b", "leave", "떠나다", 2L)
        val library = Library("en", 100L, listOf(first, second))
        ui.setContent {
            StudyTheme("en") {
                library.Screen(grade = { id, rating ->
                    library.ticks.value++
                    library.collection.value = library.collection.value.map { word ->
                        if (id != word.id) word else word.copy(
                            memory = ReviewScheduler.grade(word.memory ?: Memory(id), rating, library.ticks.value),
                        )
                    }
                })
            }
        }
        repeat(2) {
            for (word in listOf(first, second)) {
                ui.onNodeWithText(word.lemma).assertExists()
                ui.onNodeWithText(word.meaning).assertDoesNotExist()
                ui.onNode(hasProgressBarRangeInfo(ProgressBarRangeInfo(0f, 0f..1f))).assertExists()
                ui.onNodeWithText("정답 보기").performClick()
                ui.onNodeWithText("다시").performClick()
                ui.onNodeWithText("복습 완료").assertDoesNotExist()
            }
        }
        ui.onNodeWithText(first.lemma).assertExists()
        ui.onNodeWithText("남은 2개").assertDoesNotExist()
        ui.onNodeWithText("예정 시각보다 조금 일찍 복습해요.").assertDoesNotExist()
    }

    @Test
    fun returningToAnAnswerKeepsProgressAndReleasesReadsWhileAway() {
        val first = englishWord("a", "wait", "기다리다")
        val second = englishWord("b", "leave", "떠나다", 2L)
        val library = Library("en", 100L, listOf(first, second))
        val saved = SavedStateHandle()
        var visible by mutableStateOf(true)
        ui.setContent {
            StudyTheme("en") {
                if (visible) library.Screen(handle = saved, showWord = { assertEquals(second.id, it); visible = false })
            }
        }
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNode(hasProgressBarRangeInfo(ProgressBarRangeInfo(0f, 0f..1f))).assertExists()
        ui.runOnIdle {
            assertEquals(1, library.examples.subscriptionCount.value)
            assertEquals(1, library.ticks.subscriptionCount.value)
            val updated = first.copy(memory = ReviewScheduler.grade(Memory(first.id), 4, library.now))
            library.collection.value = listOf(updated, second)
        }
        ui.runOnIdle {
            assertEquals(0, library.examples.subscriptionCount.value)
            assertEquals(0, library.ticks.subscriptionCount.value)
        }
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText("떠나다").assertExists()
        ui.onNodeWithText("표현 상세").performScrollTo().performClick()
        ui.runOnIdle {
            assertEquals(0, library.examples.subscriptionCount.value)
            assertEquals(0, library.collection.subscriptionCount.value)
            library.collection.value += first.copy(id = "new", collectedAt = library.now + 1)
            visible = true
        }
        ui.onNode(hasProgressBarRangeInfo(ProgressBarRangeInfo(0.5f, 0f..1f))).assertExists()
        ui.onNodeWithText("떠나다").assertExists()
    }

    @Test
    fun manualRangeRevealsOnlyTheLabeledSentenceTranslation() {
        val line = Line(false, "Which platform?", "몇 번 승강장이야?", emptyList())
        val practice = Practice("p", "en", "승강장", "여행", "역", 1L, listOf(line))
        val source = requireNotNull(practice.rangeSource(0, 6, 14))
        val word = Word("w", "en", "platform", source.usage.sense, line.translation, 1L, "1970-01-01", listOf(source))
        val library = Library("en", 100L, listOf(word), practices = listOf(practice))
        ui.setContent {
            StudyTheme("en") { library.Screen() }
        }
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText("문장 뜻 · ${line.translation}").assertExists()
        ui.onNodeWithText(line.translation).assertDoesNotExist()
        ui.onNodeWithText(line.text).assertExists()
    }

    @Test
    fun legacyReadingKeepsTheSelectedTextWithoutGuessingAHint() {
        val line = Line(false, "森の中です。", "숲속이에요.", emptyList(), "もりのなかです。")
        val practice = Practice("forest", "ja", "숲", "산책", "위치", 1L, listOf(line))
        val source = requireNotNull(practice.rangeSource(0, 0, 1))
        val word = Word("w", "ja", "森", source.usage.sense, line.translation, 1L, "1970-01-01", listOf(source))
        val library = Library("ja", 100L, listOf(word), practices = listOf(practice))
        ui.setContent { StudyTheme("ja") { library.Screen() } }
        ui.onNodeWithText("森").assertExists()
        ui.onNodeWithText("읽는 법").assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText(line.text).assertExists()
        ui.onNodeWithContentDescription("もり").assertDoesNotExist()
    }

    @Test
    fun alignedAbbreviationOffersItsOwnHintBeforeReveal() {
        val usage = Usage(0, 2, "QR", "QR", "qr", "큐알")
        val line = Line(
            false, "QRコードです。", "큐알 코드입니다.", listOf(usage),
            "きゅーあーるコードです。", ruby = listOf(Ruby(0, 2, "きゅーあーる")),
        )
        val practice = Practice("code", "ja", "코드", "일상", "결제", 1L, listOf(line))
        val word = Word("qr", "ja", "QR", "qr", "큐알", 1L, "2026-12-25", listOf(Source(practice.id, 0, usage)))
        val library = Library("ja", 100L, listOf(word), practices = listOf(practice))
        ui.setContent { StudyTheme("ja") { library.Screen() } }
        ui.onNodeWithText("읽는 법").performClick()
        ui.onNodeWithContentDescription("きゅーあーる").assertExists()
        ui.onNodeWithText(usage.meaning).assertDoesNotExist()
    }

    @Test
    fun readingHintDoesNotRevealOrGradeAndResetsForTheNextPrompt() {
        val first = Usage(0, 2, "今日", "今日", "today", "오늘")
        val second = Usage(3, 5, "明日", "明日", "tomorrow", "내일")
        val line = Line(
            false, "今日と明日。", "오늘과 내일.", listOf(first, second), "きょうとあした。",
            ruby = listOf(Ruby(0, 2, "きょう"), Ruby(3, 5, "あした")),
        )
        val practice = Practice("days", "ja", "주말", "일상", "일정", 1L, listOf(line))
        fun word(usage: Usage) = Word(
            usage.sense, "ja", usage.lemma, usage.sense, usage.meaning, 1L, "2026-12-25",
            listOf(Source(practice.id, 0, usage)),
        )
        val library = Library("ja", 100L, listOf(word(first), word(second)), practices = listOf(practice))
        val grades = mutableListOf<String>()
        ui.setContent {
            StudyTheme("ja") { library.Screen(grade = { id, _ -> grades.add(id) }) }
        }
        ui.onNodeWithContentDescription("きょう").assertDoesNotExist()
        ui.onNodeWithText("읽는 법").performClick()
        ui.onNodeWithContentDescription("きょう").assertExists()
        ui.onNodeWithText(first.meaning, substring = true).assertDoesNotExist()
        ui.onNodeWithText(line.text).assertDoesNotExist()
        ui.onNodeWithText("좋음").assertDoesNotExist()
        ui.runOnIdle {
            assertEquals(0, library.examples.subscriptionCount.value)
            assertEquals(0, library.ticks.subscriptionCount.value)
            assertEquals(emptyList<String>(), grades)
        }
        ui.onNodeWithText("읽는 법 숨기기").performClick()
        ui.onNodeWithContentDescription("きょう").assertDoesNotExist()
        ui.onNodeWithText("읽는 법").performClick()
        ui.onNodeWithText(first.surface).performTouchInput { click() }
        ui.onNodeWithText("한자 뜻").assertDoesNotExist()
        ui.onNodeWithText("표현 상세").assertDoesNotExist()
        ui.onNodeWithText(first.meaning, substring = true).assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithContentDescription(line.reading).assertExists()
        ui.onNodeWithText("문맥 뜻 · 오늘").assertExists()
        ui.onNodeWithText("좋음").performClick()
        ui.runOnIdle {
            assertEquals(listOf(practice.id), library.lookups)
            assertEquals(listOf(first.sense), grades)
            library.collection.value = listOf(word(second))
        }
        ui.onNodeWithText(second.surface).assertExists()
        ui.onNodeWithContentDescription("あした").assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithContentDescription("あした").assertExists()
        ui.onNodeWithText("문맥 뜻 · 내일").assertExists()
    }

    @Test
    fun revealAndSourceLeaveMemoryAloneAndCompletionWaitsForPersistence() {
        val usage = Usage(0, 3, "急いで", "急ぐ", "hurry", "서두르다")
        val line = Line(true, "急いで駅に向かってるよ。", "서둘러 역으로 가고 있어.", listOf(usage))
        val practice = Practice("p", "ja", "약속", "일상", "이동", 1L, listOf(line))
        val word = Word(
            "w", "ja", usage.lemma, usage.sense, usage.meaning, 1L, "2026-12-25",
            listOf(Source(practice.id, 0, usage)),
        )
        val library = Library("ja", 100L, listOf(word), practices = listOf(practice))
        val actions = mutableListOf<String>()
        ui.setContent {
            StudyTheme("ja") {
                library.Screen(
                    back = { actions.add("back") },
                    open = { id, index -> actions.add("open $id $index") },
                    grade = { id, rating -> actions.add("grade $id $rating") },
                )
            }
        }

        ui.onNodeWithText(usage.lemma).assertExists()
        ui.onNodeWithText("읽는 법").assertDoesNotExist()
        ui.onNodeWithText(usage.surface).assertDoesNotExist()
        ui.onNodeWithText(word.meaning).assertDoesNotExist()
        ui.onNodeWithText("좋음").assertDoesNotExist()
        ui.onNodeWithText("정답 보기").performClick()
        ui.onNodeWithText("急いで · 서두르다").assertExists()
        ui.onNodeWithText(word.meaning).assertDoesNotExist()
        ui.onNodeWithText(line.text).assertExists()
        ui.onNodeWithText(line.translation).assertExists()
        ui.onNodeWithText("원문 보기").performScrollTo().assertIsDisplayed().performClick()
        ui.runOnIdle { assertEquals(listOf("open p 0"), actions) }

        ui.onAllNodesWithText("한 번 더").assertCountEquals(3)
        ui.onNodeWithText("1분").assertDoesNotExist()
        ui.onNodeWithText("10분").assertDoesNotExist()
        ui.onNodeWithText("다시").performClick()
        ui.onNodeWithText("복습 완료").assertDoesNotExist()
        ui.runOnIdle {
            assertEquals(listOf("open p 0", "grade w 1"), actions)
            val updated = word.copy(memory = ReviewScheduler.grade(Memory(word.id), 1, library.now))
            library.collection.value = listOf(updated)
        }
        for (step in 1..2) {
            ui.onNodeWithText("단어 복습").assertExists()
            ui.onNodeWithText("학습 ${step}단계").assertDoesNotExist()
            ui.onNodeWithText(word.meaning).assertDoesNotExist()
            ui.onNodeWithText("정답 보기").performClick()
            ui.onAllNodesWithText("한 번 더").assertCountEquals(if (step == 1) 3 else 2)
            ui.onNodeWithText("좋음").performClick()
            ui.onNodeWithText("복습 완료").assertDoesNotExist()
            ui.runOnIdle {
                assertEquals("grade w 3", actions.last())
                val current = requireNotNull(library.collection.value.single().memory)
                library.ticks.value++
                val at = library.ticks.value
                library.collection.value = listOf(word.copy(memory = ReviewScheduler.grade(current, 3, at)))
            }
        }
        ui.onNodeWithText("복습 완료").assertExists()
        ui.onNodeWithText("1개 표현").assertExists()
        ui.runOnIdle {
            assertEquals(0, library.examples.subscriptionCount.value)
            assertEquals(0, library.ticks.subscriptionCount.value)
            assertEquals(1, library.collection.subscriptionCount.value)
        }
        ui.onNodeWithText("마치기").performClick()
        ui.runOnIdle { assertEquals("back", actions.last()) }
    }
}
