package io.github.miinhho.study.chat

import io.github.miinhho.study.expression.rangeSource
import android.app.Application
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.performCustomAccessibilityActionWithLabel
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.junit4.v2.createComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToKey
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextRange
import io.github.miinhho.study.model.Glyph
import io.github.miinhho.study.model.Line
import io.github.miinhho.study.model.Practice
import io.github.miinhho.study.model.Ruby
import io.github.miinhho.study.model.Progress
import io.github.miinhho.study.model.Settings
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.model.Study
import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.model.StudyLine
import io.github.miinhho.study.model.Usage
import io.github.miinhho.study.model.Word
import io.github.miinhho.study.ui.StudyTheme
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOf
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@OptIn(ExperimentalTestApi::class)
internal fun SemanticsNodeInteraction.chooseExpression(start: Int, end: Int) {
    performSemanticsAction(SemanticsActions.SetSelection) { it(start, end, true) }
    performCustomAccessibilityActionWithLabel("표현 담기")
}

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ChatScreenTest {
    @get:Rule
    val ui = createComposeRule()

    private val hurry = Usage(0, 3, "急いで", "急ぐ", "hurry", "서두르다")
    private val practice = Practice(
        "train", "ja", "막차", "이동", "역 앞", 1,
        listOf(
            Line(false, "急いで！", "서둘러!", listOf(hurry), "いそいで！", ruby = listOf(Ruby(0, 1, "いそ"))),
            Line(true, "はい。", "네.", emptyList()),
        ),
    )
    private val saved = mutableListOf<Source>()
    private val lookups = mutableListOf<Source>()
    private val folders = mutableListOf<String>()
    private val opened = mutableListOf<String>()
    private val completionRequests = mutableListOf<Boolean>()
    private val preferences = mutableStateOf(Settings(mask = true, reduceMotion = true))
    private val progress = mutableStateOf<Progress?>(null)
    private val updatedPractice = mutableStateOf<Practice?>(null)

    private fun show(
        words: List<Word> = emptyList(),
        sample: Practice = practice,
        fontScale: Float? = null,
        save: suspend (Source) -> String = { saved.add(it); "item" },
        onCompletion: suspend (Boolean) -> Unit = { completionRequests.add(it) },
        observeWord: (Source) -> Flow<Word?> = { source ->
            flowOf(words.find { it.lemma == source.usage.lemma && it.sense == source.usage.sense })
        },
    ) {
        ui.setContent {
            val state = ChatUiState(updatedPractice.value ?: sample, progress.value, preferences.value)
            val density = LocalDensity.current
            CompositionLocalProvider(LocalDensity provides Density(density.density, fontScale ?: density.fontScale)) {
                StudyTheme("ja") {
                    ChatScreen(
                        state, sample.id, null, {}, {}, onCompletion, { _, _, _ -> },
                        log = { kind, _, source -> if (kind == "lookup") lookups.add(requireNotNull(source)) },
                        collect = save,
                        word = { opened.add(it) },
                        picker = { folders.add(it) },
                        settings = { transform -> preferences.value = transform(preferences.value) },
                        openSettings = {},
                        observeWord = observeWord,
                    )
                }
            }
        }
    }

    @Test
    @Config(qualifiers = "w320dp-h740dp-mdpi")
    fun turningOffTranslationsKeepsTheSpeakingPromptUntilRevealed() {
        show()
        val mask = ui.onNodeWithContentDescription("내 대사 가리기")
        val translation = ui.onNodeWithContentDescription("한국어 번역")
        translation.assertIsOn().performClick()
        translation.assertIsOff()
        mask.assertIsOn()
        ui.onNodeWithText("서둘러!").assertDoesNotExist()
        ui.onNodeWithText("네.").assertIsDisplayed()
        ui.onNodeWithText("はい。").assertDoesNotExist()
        ui.onNodeWithText("대사 보기").performClick()
        ui.onNodeWithText("はい。").assertIsDisplayed()
        ui.onNodeWithText("네.").assertDoesNotExist()
        mask.performClick()
        mask.assertIsOff().performClick()
        ui.onNodeWithText("はい。").assertDoesNotExist()
        ui.onNodeWithText("네.").assertIsDisplayed()
        translation.assertIsOff().performClick()
        ui.onNodeWithText("서둘러!").assertIsDisplayed()
    }

    @Test
    fun studyArrivalUpdatesTheOpenSheetWithoutRecordingAnotherLookup() {
        show()
        ui.onNodeWithText("急いで！").chooseExpression(0, 3)
        ui.onNodeWithText("いそぐ").assertDoesNotExist()
        val item = StudyItem(0, 3, "hurry", "서두르다", "いそいで", "いそぐ", listOf("急"))
        val material = Study(listOf(
            StudyLine(listOf(item), emptyList(), listOf(Glyph(0, "急"))),
            StudyLine(emptyList(), emptyList(), emptyList()),
        ))
        ui.runOnIdle { updatedPractice.value = practice.copy(study = material) }
        ui.onNodeWithText("いそぐ").assertIsDisplayed()
        ui.onNodeWithText("急ぐ 저장").performClick()
        ui.runOnIdle {
            assertEquals(saved.single().identity, lookups.single().identity)
            assertEquals(item, saved.single().study)
        }
    }

    @Test
    fun repeatedFinishTapsSubmitOneWriteAndReenableTheActionWhenItReturns() {
        val pending = CompletableDeferred<Unit>()
        show(onCompletion = { completionRequests.add(it); pending.await() })
        ui.onNode(hasScrollToIndexAction()).performScrollToKey("completion")
        val button = ui.onNodeWithText("실습 완료").performScrollTo()
        val tap = requireNotNull(button.fetchSemanticsNode().config[SemanticsActions.OnClick].action)
        ui.runOnIdle {
            tap()
            tap()
        }
        button.assertIsNotEnabled()
        ui.runOnIdle {
            assertEquals(listOf(true), completionRequests)
            pending.complete(Unit)
        }
        button.performClick()
        ui.runOnIdle { assertEquals(listOf(true, true), completionRequests) }
    }

    @Test
    fun finishingIsExplicitAndUndoPreservesTheBookmark() {
        val atEnd = Progress(practice.id, line = 1, offset = practice.lines.last().text.length, savedAt = 10L)
        progress.value = atEnd
        show(fontScale = 1.3f)
        ui.onNode(hasScrollToIndexAction()).performScrollToKey("completion")
        ui.runOnIdle { assertEquals(emptyList<Boolean>(), completionRequests) }
        ui.onNodeWithText("실습 완료").performScrollTo().performClick()
        ui.runOnIdle {
            assertEquals(listOf(true), completionRequests)
            progress.value = atEnd.copy(completedAt = 20L)
        }
        ui.onNodeWithText("완료한 실습").performScrollTo().assertIsDisplayed()
        ui.onNodeWithText("완료 취소").performClick()
        ui.runOnIdle {
            assertEquals(listOf(true, false), completionRequests)
            progress.value = atEnd
        }
        ui.onNodeWithText("실습 완료").assertExists()
        ui.onNodeWithContentDescription("실습 저장").assertIsOn()
    }

    @Test
    fun collectionReadsOnlyWhileSelectedAndWaitsForAnExistingWord() {
        val result = MutableSharedFlow<Word?>(replay = 1)
        val source = Source(practice.id, 0, hurry)
        show { selected ->
            assertEquals(source, selected)
            result
        }
        ui.runOnIdle { assertEquals(0, result.subscriptionCount.value) }
        ui.onNodeWithText("急いで！").chooseExpression(0, 3)
        ui.onNodeWithText("저장 여부 확인 중…").assertExists()
        ui.runOnIdle {
            assertEquals(1, result.subscriptionCount.value)
            result.tryEmit(Word("original", "ja", "急ぐ", "hurry", "서두르다", 1, "2026-09-02", listOf(source)))
        }
        ui.onNodeWithText("急ぐ").performClick()
        ui.runOnIdle {
            assertEquals(0, result.subscriptionCount.value)
            assertEquals(listOf("original"), opened)
            assertEquals(emptyList<Source>(), saved)
        }
    }

    @Test
    @OptIn(ExperimentalTestApi::class)
    fun changingRangeAndPressingThePreviousButtonInOneFrameDoesNotOpenThePreviousWord() {
        val source = Source(practice.id, 0, hurry)
        show(listOf(Word("original", "ja", "急ぐ", "hurry", "서두르다", 1, "2026-09-02", listOf(source))))
        val line = ui.onNodeWithText("急いで！")
        line.chooseExpression(0, 3)
        val select = requireNotNull(line.fetchSemanticsNode().config[SemanticsActions.SetSelection].action)
        val open = requireNotNull(
            ui.onNodeWithText("急ぐ").fetchSemanticsNode().config[SemanticsActions.OnClick].action,
        )
        ui.runOnIdle {
            select(0, 2, true)
            open()
        }
        ui.onNodeWithContentDescription("단어장에 담기").assertDoesNotExist()
        line.performCustomAccessibilityActionWithLabel("표현 담기")
        ui.onNodeWithText("急い 저장").performClick()
        ui.runOnIdle {
            assertEquals(emptyList<String>(), opened)
            assertEquals(listOf(practice.rangeSource(0, 0, 2)), saved)
            assertEquals(listOf(source) + saved, lookups)
        }
    }

    @Test
    fun outsideTapClosesSheetWithoutActivatingTheUnderlyingLine() {
        show()
        ui.onNodeWithText("急いで！").chooseExpression(0, 3)
        ui.onNodeWithText("急ぐ 저장").assertIsDisplayed()
        ui.onNodeWithText("急いで！").performTouchInput { click() }
        ui.onNodeWithText("急ぐ 저장").assertDoesNotExist()
        ui.runOnIdle {
            assertEquals(listOf(Source("train", 0, hurry)), lookups)
            assertEquals(emptyList<Source>(), saved)
        }
    }

    @Test
    fun unsuccessfulLookupCanRetryWithoutRecordingAnotherEncounter() {
        var attempts = 0
        show {
            flow {
                if (++attempts == 1) error("read failed")
                emit(null)
            }
        }
        ui.onNodeWithText("急いで！").chooseExpression(0, 3)
        ui.onNodeWithText("저장 여부 다시 확인").performClick()
        ui.onNodeWithText("急ぐ 저장").performClick()
        ui.runOnIdle {
            assertEquals(2, attempts)
            assertEquals(listOf(Source(practice.id, 0, hurry)), saved)
            assertEquals(saved, lookups)
        }
    }

    @Test
    @Config(qualifiers = "w360dp-h720dp-mdpi")
    @GraphicsMode(GraphicsMode.Mode.NATIVE)
    fun enablingLongTranslationsKeepsTheLoopingLineInView() {
        val sample = practice.copy(
            lines = listOf(
                practice.lines.first().copy(translation = "막차가 곧 출발하니까 지금 바로 서둘러야 해요. ".repeat(35)),
                practice.lines.last(),
                practice.lines.first(),
            ),
        )
        val playback = mutableStateOf(Playback(line = 1, playing = true, repeating = true))
        val settings = mutableStateOf(Settings(translation = false, reduceMotion = true))
        ui.setContent {
            StudyTheme("ja") {
                ChatContent(sample, settings.value, false, playback) { action ->
                    if (action == ChatAction.ToggleTranslation) settings.value = settings.value.copy(translation = true)
                }
            }
        }
        ui.onNodeWithText("はい。").assertIsDisplayed()
        ui.onNodeWithContentDescription("한국어 번역").assertIsOff().performClick()
        ui.onNodeWithContentDescription("한국어 번역").assertIsOn()
        ui.onNodeWithText("はい。").assertIsDisplayed()
        ui.onNodeWithText("네.").assertIsDisplayed()
        ui.onNodeWithContentDescription("문장 일시정지").assertIsDisplayed()
    }

    @Test
    fun bubbleSpeakerRequestsOnlyThatLineAndBottomPlayRequestsTheDialogue() {
        val actions = mutableListOf<ChatAction>()
        val playback = mutableStateOf(Playback())
        ui.setContent {
            StudyTheme("ja") {
                ChatContent(practice, Settings(reduceMotion = true), false, playback) { actions.add(it) }
            }
        }
        ui.onAllNodesWithContentDescription("문장 재생")[0].performClick()
        ui.onNodeWithContentDescription("재생").performClick()
        ui.runOnIdle { playback.value = Playback(playing = true) }
        ui.onNodeWithContentDescription("문장 일시정지").performClick()
        ui.onNodeWithContentDescription("일시정지").performClick()
        ui.runOnIdle {
            assertEquals(listOf(ChatAction.PlayLine(0), ChatAction.Play, ChatAction.Pause, ChatAction.Pause), actions)
        }
    }

    @Test
    fun bookmarkAndRepeatReflectTheSavedPracticeAndPlayingLine() {
        val bookmarked = mutableStateOf(false)
        val playback = mutableStateOf(Playback())
        val actions = mutableListOf<ChatAction>()
        ui.setContent {
            StudyTheme("ja") {
                ChatContent(practice, Settings(reduceMotion = true), bookmarked.value, playback) { actions.add(it) }
            }
        }
        ui.onNodeWithContentDescription("실습 저장").assertIsOff().performClick()
        ui.runOnIdle { bookmarked.value = true }
        ui.onNodeWithContentDescription("실습 저장").assertIsOn()
        val repeats = ui.onAllNodesWithContentDescription("한 문장 반복")
        repeats[1].performScrollTo().assertIsOff().performClick()
        ui.runOnIdle { playback.value = Playback(line = 1, playing = true, repeating = true) }
        repeats[0].assertIsOff()
        repeats[1].assertIsOn().performClick()
        ui.runOnIdle { assertEquals(listOf(ChatAction.Bookmark, ChatAction.Loop(1), ChatAction.Loop(1)), actions) }
    }

    @Test
    fun wordOffsetsUpdateAccessibleProgressWithoutAdvancingSentenceControls() {
        val playback = mutableStateOf(Playback(playing = true))
        ui.setContent {
            StudyTheme("ja") {
                ChatContent(practice, Settings(reduceMotion = true), false, playback) {}
            }
        }
        fun progress(line: Int) = ui.onNodeWithContentDescription("전체 2문장 중 ${line}번째 문장")
            .fetchSemanticsNode().config[SemanticsProperties.ProgressBarRangeInfo].current

        assertEquals(0f, progress(1))
        ui.runOnIdle { playback.value = playback.value.copy(offset = 2) }
        assertEquals(0.25f, progress(1))
        ui.onNodeWithContentDescription("이전 문장").assertIsNotEnabled()
        ui.runOnIdle { playback.value = Playback(line = 1, playing = true) }
        assertEquals(0f, progress(2))
        ui.runOnIdle { playback.value = Playback(line = 1, offset = practice.lines.last().text.length) }
        assertEquals(0.5f, progress(2))
        ui.onNodeWithContentDescription("처음부터 다시 재생").assertIsDisplayed()
        ui.runOnIdle { playback.value = Playback(line = 0, finished = setOf(1)) }
        assertEquals(0.5f, progress(1))
        ui.runOnIdle { playback.value = Playback(line = 1, finished = setOf(0)) }
        assertEquals(0.5f, progress(2))
        ui.onNodeWithContentDescription("다음 문장").assertIsNotEnabled()
    }

    @Test
    fun wholeLineSavesEachSpeakersExactTextAndTranslationOnlyAfterReveal() {
        show()
        val buttons = ui.onAllNodesWithContentDescription("문장 전체 담기")
        buttons.assertCountEquals(1)
        buttons[0].performScrollTo().assertIsDisplayed().performClick()
        ui.onNode(hasClickAction() and hasText("서둘러!") and hasText("急いで！")).assertIsDisplayed()
        ui.onNodeWithText("急いで！ 저장").performClick()

        ui.onNode(hasScrollToIndexAction()).performScrollToKey("train:1")
        ui.onNodeWithText("대사 보기", substring = true).performScrollTo().assertIsDisplayed().performClick()
        ui.onNodeWithText("はい。").assertIsDisplayed()
        // LazyColumn can dispose the first bubble once the second expands.
        buttons.onLast().performScrollTo().assertIsDisplayed().performClick()
        ui.onNode(hasClickAction() and hasText("네.") and hasText("はい。")).assertIsDisplayed()
        ui.onNodeWithText("はい。 저장").performClick()
        ui.runOnIdle {
            assertEquals(
                listOf(
                    Source("train", 0, Usage(0, 4, "急いで！", "急いで！", "manual:train:0:0:4", "서둘러!")),
                    Source("train", 1, Usage(0, 3, "はい。", "はい。", "manual:train:1:0:3", "네.")),
                ),
                saved,
            )
            assertEquals(saved, lookups)
        }
    }

    @Test
    fun overlappingWordOffersChunkInExpressionSheet() {
        val chunk = Usage(0, 5, "急いで来て", "急いで来て", "chunk:train:0:0:5", "서둘러 오다")
        val sample = practice.copy(lines = listOf(
            Line(false, "急いで来て！", "서둘러 와!", listOf(hurry), chunks = listOf(chunk)),
            practice.lines.last(),
        ))
        show(sample = sample)
        ui.onNodeWithText("急いで来て！").chooseExpression(0, 3)
        ui.onNodeWithText("急いで来て").performScrollTo().performClick()
        ui.onNodeWithText("急いで来て").assertExists()
        ui.onNodeWithText("急いで来て 저장").performClick()
        ui.runOnIdle { assertEquals(listOf(Source("train", 0, chunk)), saved) }
    }

    @Test
    fun nestedChunksCanBeChosenAndReturnedToTheWord() {
        val text = "We make it in time."
        fun chunk(start: Int, end: Int): Usage {
            val form = text.substring(start, end)
            return Usage(start, end, form, form, "chunk:train:0:$start:$end", "뜻 $start-$end")
        }
        val word = Usage(14, 18, "time", "time", "time", "시간")
        val chunks = listOf(chunk(3, 18), chunk(3, 10), chunk(8, 18), chunk(11, 18))
        val sample = practice.copy(lines = listOf(
            Line(false, text, "제시간에 해냈어.", listOf(word), chunks = chunks), practice.lines.last(),
        ))
        show(sample = sample)
        ui.onNodeWithText(text).chooseExpression(14, 18)
        ui.onNodeWithText("make it in time").performScrollTo().performClick()
        ui.onNodeWithContentDescription("단어장에 담기").assertIsDisplayed()
        ui.onNodeWithText("time").performScrollTo().performClick()
        ui.onNodeWithContentDescription("단어장에 담기").assertIsDisplayed().performClick()
        ui.runOnIdle { assertEquals(listOf(Source("train", 0, word)), saved) }
    }

    @Test
    @Config(qualifiers = "w320dp-h620dp-mdpi")
    fun longJapaneseNestedOptionsRemainReachableAtLargeFontScale() {
        val text = "声が震えたって、そんなに気にしなくていいよ。"
        fun chunk(start: Int, end: Int, meaning: String): Usage {
            val surface = text.substring(start, end)
            return Usage(start, end, surface, surface, "chunk:train:0:$start:$end", meaning)
        }
        val chunks = listOf(chunk(0, 21, "목소리가 떨려도 그렇게 신경 쓰지 않아도 돼"),
            chunk(0, 7, "목소리가 떨려도"), chunk(8, 21, "그렇게 신경 쓰지 않아도 돼"))
        val word = Usage(12, 18, "気にしなくて", "気にしない", "worry", "신경 쓰지 않고")
        val sample = practice.copy(lines = listOf(
            Line(false, text, "목소리가 떨려도 그렇게 신경 쓰지 않아도 돼.", listOf(word), chunks = chunks),
            practice.lines.last(),
        ))
        show(sample = sample, fontScale = 1.8f)
        ui.onNodeWithText(text).chooseExpression(12, 18)
        ui.onNodeWithText(chunks[0].surface).performScrollTo().performClick()
        ui.onNodeWithText(chunks[1].surface).performScrollTo().performClick()
        ui.onNodeWithContentDescription("단어장에 담기").assertIsDisplayed().performClick()
        ui.runOnIdle { assertEquals(listOf(Source("train", 0, chunks[1])), saved) }
    }

    @Test
    @GraphicsMode(GraphicsMode.Mode.NATIVE)
    fun tapOnRightHalfOfFirstKanjiKeepsOriginalWordRange() {
        val bag = Usage(0, 2, "荷物", "荷物", "bag", "짐")
        val line = Line(false, "荷物です。", "짐입니다.", listOf(bag), "にもつです。", ruby = listOf(Ruby(0, 2, "にもつ")))
        show(sample = practice.copy(lines = listOf(line, practice.lines.last())))
        val original = ui.onNodeWithText("です。", substring = true)
        val layouts = mutableListOf<TextLayoutResult>()
        original.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layouts) }
        val glyph = layouts.single().getBoundingBox(0)
        original.performTouchInput { click(glyph.center.copy(x = glyph.right - glyph.width / 4)) }
        ui.onNodeWithText("짐").assertExists()
        ui.runOnIdle { assertEquals(listOf(Source("train", 0, bag)), lookups) }
    }

    @Test
    @GraphicsMode(GraphicsMode.Mode.NATIVE)
    fun tapSelectsTheDictionaryFormAndFolderAssignmentIsOptional() {
        show()
        ui.onNodeWithText("はい。").assertDoesNotExist()
        // The reading is drawn over the kanji without a separate kana row.
        ui.onNodeWithText("いそいで！").assertDoesNotExist()
        val original = ui.onNodeWithText("急いで！")
        val layouts = mutableListOf<TextLayoutResult>()
        original.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layouts) }
        val glyph = layouts.single().getBoundingBox(1)
        original.performTouchInput { click(glyph.center) }
        ui.onNodeWithText("急いで · 서두르다").assertExists()
        ui.onNodeWithText("急ぐ").assertExists()
        ui.onNodeWithText("서두르다").assertDoesNotExist()
        ui.onNodeWithText("急ぐ 저장").performClick()
        ui.onNodeWithContentDescription("단어장에 담기").assertDoesNotExist()
        ui.runOnIdle {
            assertEquals(listOf(Source("train", 0, hurry)), saved)
            assertEquals(saved, lookups)
            assertEquals(emptyList<String>(), folders)
        }
        ui.onNodeWithText("단어장 선택").performClick()
        ui.runOnIdle { assertEquals(listOf("item"), folders) }
    }

    @Test
    fun failedCollectionKeepsTheSelectionUntilRetryOpensThePicker() {
        var attempts = 0
        show(save = {
            if (++attempts == 1) error("write failed")
            saved.add(it)
            "saved"
        })
        ui.onNodeWithText("急いで！").chooseExpression(0, 3)
        ui.onNodeWithContentDescription("단어장에 담기").performClick()
        ui.onNodeWithText("저장하지 못했어요. 다시 시도해 주세요.").assertExists()
        ui.runOnIdle { assertEquals(emptyList<String>(), folders) }
        ui.onNodeWithContentDescription("단어장에 담기").performClick()
        ui.onNodeWithText("저장하지 못했어요. 다시 시도해 주세요.").assertDoesNotExist()
        ui.runOnIdle {
            assertEquals(listOf("saved"), folders)
            assertEquals(listOf(Source("train", 0, hurry)), saved)
            assertEquals(saved, lookups)
        }
    }

    @Test
    fun switchingFromSheetToNativeSelectionKeepsTheManuallyScrolledLine() {
        val lines = List(24) { Line(false, "行番号$it", "대사 $it", emptyList()) }
        show(sample = practice.copy(lines = lines))
        ui.onNode(hasScrollToIndexAction()).performScrollToKey("train:20")
        val text = ui.onNodeWithText("行番号20")
        text.chooseExpression(0, 1)
        ui.onNodeWithText("行 저장").assertExists()
        text.performSemanticsAction(SemanticsActions.SetSelection) { it(1, 3, true) }
        ui.onNodeWithText("行 저장").assertDoesNotExist()
        text.assertIsDisplayed()
        assertEquals(TextRange(1, 3), text.fetchSemanticsNode().config[SemanticsProperties.TextSelectionRange])
    }

    @Test
    fun pickingAFolderCollectsTheSelectedSourceBeforeOpeningThePicker() {
        show()
        ui.onNodeWithText("急いで！").chooseExpression(0, 3)
        ui.onNodeWithContentDescription("단어장에 담기").performClick()
        ui.runOnIdle {
            assertEquals(listOf(Source("train", 0, hurry)), saved)
            assertEquals(listOf("item"), folders)
            assertEquals(emptyList<String>(), opened)
        }
    }

    @Test
    fun pickingFoldersForAnExistingSourceNeverCollectsAgain() {
        val existing = Source("train", 0, hurry)
        show(listOf(Word("existing", "ja", "急ぐ", "hurry", "서두르다", 1, "2026-09-02", listOf(existing))))
        ui.onNodeWithText("急いで！").chooseExpression(0, 3)
        ui.onNodeWithText("저장됨 · 단어장 분류").performClick()
        ui.runOnIdle {
            assertEquals(emptyList<Source>(), saved)
            assertEquals(listOf("existing"), folders)
            assertEquals(emptyList<String>(), opened)
        }
    }

    @Test
    fun choosingFoldersDoesNotImplicitlyLinkANewExample() {
        val previous = Source("earlier", 0, hurry)
        show(listOf(Word("item", "ja", "急ぐ", "hurry", "서두르다", 1, "2026-09-02", listOf(previous))))
        ui.onNodeWithText("急いで！").chooseExpression(0, 3)
        ui.onNodeWithText("이 예문도 담기").assertExists()
        ui.onNodeWithContentDescription("단어장에 담기").performClick()
        ui.runOnIdle {
            assertEquals(emptyList<Source>(), saved)
            assertEquals(listOf("item"), folders)
        }
    }

    @Test
    fun existingSenseLinksNewContextAndOpensTheOriginalItem() {
        val previous = Source("earlier", 2, hurry)
        show(listOf(Word("item", "ja", "急ぐ", "hurry", "서두르다", 1, "2026-09-02", listOf(previous))))
        ui.onNodeWithText("急いで！").chooseExpression(0, 3)
        ui.onNodeWithText("이 예문도 담기").performClick()
        ui.runOnIdle {
            assertEquals(listOf(Source("train", 0, hurry)), saved)
            assertEquals(listOf("item"), opened)
            assertEquals(emptyList<String>(), folders)
        }
    }

    @Test
    @OptIn(ExperimentalTestApi::class)
    fun draggingAcrossPunctuationPreservesTheEntireSelection() {
        show()
        val text = ui.onNodeWithText("急いで！")
        for (range in listOf(TextRange(0, 3), TextRange(0, 4), TextRange(4, 0))) {
            text.performSemanticsAction(SemanticsActions.SetSelection) {
                it(range.start, range.end, true)
            }
            assertEquals(range, text.fetchSemanticsNode().config[SemanticsProperties.TextSelectionRange])
        }
        ui.onNodeWithContentDescription("단어장에 담기").assertDoesNotExist()
        ui.runOnIdle { assertEquals(emptyList<Source>(), lookups) }
        text.performCustomAccessibilityActionWithLabel("표현 담기")
        ui.onNodeWithText("急いで！ 저장").performClick()
        ui.runOnIdle {
            val use = saved.single().usage
            assertEquals("急いで！", use.surface)
            assertEquals(TextRange(0, 4), TextRange(use.start, use.end))
            assertTrue(use.sense.startsWith("manual:"))
        }
    }

    @Test
    @OptIn(ExperimentalTestApi::class)
    fun selectingBeforeQuestionMarkPreservesUtf16RangeWhenSaved() {
        val text = "🚆 Can we make it?"
        val surface = text.substring(3)
        val chunk = Usage(3, text.length, surface, surface, "chunk:train:0:3:${text.length}", "시간에 맞춰 갈 수 있을까?")
        val word = Usage(10, 17, "make it", "make it", "arrive", "시간에 맞춰 오다")
        val sample = practice.copy(lang = "en", lines = listOf(
            Line(false, text, "시간에 맞춰 갈 수 있을까?", listOf(word), chunks = listOf(chunk)),
            Line(true, "Sure.", "물론이지.", emptyList()),
        ))
        show(sample = sample)
        val field = ui.onNodeWithText(text)
        val range = TextRange(3, text.length - 1)
        field.performSemanticsAction(SemanticsActions.SetSelection) { it(range.start, range.end, true) }
        assertEquals(range, field.fetchSemanticsNode().config[SemanticsProperties.TextSelectionRange])
        field.performCustomAccessibilityActionWithLabel("표현 담기")
        ui.onNodeWithText("Can we make it 저장").performClick()
        ui.runOnIdle {
            val selected = saved.single().usage
            assertEquals("Can we make it", selected.surface)
            assertEquals(range, TextRange(selected.start, selected.end))
            assertTrue(selected.sense.startsWith("manual:"))
        }
    }

    @Test
    fun nativeSelectionPreservesUnmappedRangeAndSource() {
        show()
        ui.onNodeWithText("急いで！").chooseExpression(0, 2)
        ui.onNodeWithText("急い").assertExists()
        ui.onNode(hasClickAction() and hasText("서둘러!") and hasText("急い")).assertDoesNotExist()
        ui.onNodeWithText("急い 저장").performClick()
        ui.runOnIdle {
            assertEquals(listOf(Source("train", 0, Usage(0, 2, "急い", "急い", "manual:train:0:0:2", "서둘러!"))), saved)
            assertEquals(saved, lookups)
        }
    }
}
