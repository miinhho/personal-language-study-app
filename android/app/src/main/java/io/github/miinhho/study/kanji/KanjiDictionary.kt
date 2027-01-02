package io.github.miinhho.study.kanji

import android.content.res.AssetManager

internal class KanjiDictionary(private val assets: AssetManager) {
    private val rows by lazy {
        assets.open("kanji.tsv").bufferedReader().useLines { lines ->
            lines.associate { it.substringBefore('\t') to it.substringAfter('\t') }
        }
    }

    operator fun get(glyph: String): CharacterInfo {
        val fields = rows[glyph].orEmpty().split('\t')
        fun readings(index: Int) = fields.getOrNull(index)?.takeIf { it.isNotEmpty() }?.split(' ').orEmpty()
        return CharacterInfo(glyph, fields.first(), kun = readings(1), on = readings(2), other = readings(3))
    }
}
