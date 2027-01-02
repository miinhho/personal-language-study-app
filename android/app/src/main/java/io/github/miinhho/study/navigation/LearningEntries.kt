package io.github.miinhho.study.navigation

import androidx.compose.runtime.remember
import androidx.compose.runtime.snapshotFlow
import io.github.miinhho.study.search.SearchScreen
import androidx.navigation3.runtime.EntryProviderScope
import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.PageSurface
import io.github.miinhho.study.ScreenState
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.arrange.ArrangeRoute
import io.github.miinhho.study.grammar.GrammarLessonScreen
import io.github.miinhho.study.grammar.GrammarSearchScreen
import io.github.miinhho.study.kanji.KanjiDetail
import io.github.miinhho.study.kanji.KanjiReview
import io.github.miinhho.study.kanji.KanjiSearch
import io.github.miinhho.study.model.Source
import io.github.miinhho.study.review.ExerciseResults
import io.github.miinhho.study.review.completedExercises
import io.github.miinhho.study.studyClock

internal fun EntryProviderScope<NavKey>.learningEntries(
    lang: String,
    model: StudyViewModel,
    nav: StudyNavigator,
    showWord: (String) -> Unit,
    pickFolder: (String) -> Unit,
) {
    fun source(item: Source) = nav.openSource(item.practiceId, item.line)
    fun glyph(value: String) = nav.go(Glyph(value))
    entry<SearchKanji> { route ->
        PageSurface({ nav.active(route) }) {
            KanjiSearch(model, { nav.leave(route) }, ::glyph)
        }
    }
    entry<Glyph> { route ->
        PageSurface({ nav.active(route) }) {
            KanjiDetail(model, route.glyph, { nav.leave(route) }, {
                if (route.reviewing) nav.leave(route) else nav.go(GlyphReview(it))
            }, ::source)
        }
    }
    entry<GlyphReview> { route ->
        PageSurface({ nav.active(route) }) {
            KanjiReview(model, route.glyph, { nav.leave(route) },
                { nav.go(Glyph(it, reviewing = true)) }, ::source)
        }
    }
    entry<SearchGrammar> { route ->
        PageSurface({ nav.active(route) }) {
            GrammarSearchScreen(model, { nav.leave(route) }) { nav.go(Lesson(it)) }
        }
    }
    entry<Lesson> { route ->
        PageSurface({ nav.active(route) }) {
            GrammarLessonScreen(route.id, route.example, model, { nav.leave(route) }, {
                nav.leave(route)
                nav.go(Lesson(it))
            }, showWord, pickFolder)
        }
    }
    entry<SearchReview> { route ->
        PageSurface({ nav.active(route) }) {
            SearchScreen(false, { nav.leave(route) }) { query ->
                val items = remember(model, lang, query) {
                    model.queries.completedExercises(lang, studyClock, snapshotFlow { query.value })
                }
                ScreenState(items) { rows ->
                    ExerciseResults(rows) { nav.go(Arrange(it)) }
                }
            }
        }
    }
    entry<Arrange> { route ->
        PageSurface({ nav.active(route) }) {
            ArrangeRoute(lang, route.id, model.queries, { nav.leave(route) }, { nav.openChat(route.id, it) })
        }
    }
}
