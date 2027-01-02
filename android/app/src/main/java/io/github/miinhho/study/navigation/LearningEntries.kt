package io.github.miinhho.study.navigation

import androidx.navigation3.runtime.EntryProviderScope
import androidx.navigation3.runtime.NavKey
import io.github.miinhho.study.PageSurface
import io.github.miinhho.study.StudyViewModel
import io.github.miinhho.study.arrange.SentenceReview
import io.github.miinhho.study.grammar.GrammarLessonScreen
import io.github.miinhho.study.grammar.GrammarSearchScreen
import io.github.miinhho.study.kanji.KanjiDetail
import io.github.miinhho.study.kanji.KanjiReview
import io.github.miinhho.study.kanji.KanjiSearch
import io.github.miinhho.study.model.Source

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
                nav.reviewGlyph(route, it)
            }, ::source, showWord, route.source, route.attribution, route.reviewing, nav.active(route))
        }
    }
    entry<GlyphReview> { route ->
        PageSurface({ nav.active(route) }) {
            KanjiReview(model, nav.active(route), route.glyph, { nav.leave(route) },
                { nav.go(Glyph(it, reviewing = true)) }, ::source)
        }
    }
    entry<SearchGrammar> { route ->
        PageSurface({ nav.active(route) }) {
            GrammarSearchScreen(model, { nav.leave(route) }) { nav.openLesson(it) }
        }
    }
    entry<Lesson> { route ->
        PageSurface({ nav.active(route) }) {
            GrammarLessonScreen(route.id, route.example, model, nav.active(route), { nav.leave(route) }, {
                nav.leave(route)
                nav.openLesson(it)
            }, showWord, pickFolder)
        }
    }
    entry<SentenceSession> { route ->
        PageSurface({ nav.active(route) }) {
            SentenceReview(lang, model, nav.active(route), { nav.leave(route) }, nav::openSource, showWord)
        }
    }
}
