package io.github.miinhho.study.data

import io.github.miinhho.study.model.StudyItem
import io.github.miinhho.study.model.Usage

internal data class SearchLine(val text: String, val translation: String)
internal data class SearchExample(val usage: Usage, val line: SearchLine?, val study: StudyItem? = null)
internal data class SearchEntry(val label: WordLabel, val examples: List<SearchExample>)
