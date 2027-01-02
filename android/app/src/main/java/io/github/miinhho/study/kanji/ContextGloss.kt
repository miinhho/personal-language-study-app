package io.github.miinhho.study.kanji

import io.github.miinhho.study.model.Usage

// PrepareKanji may prefix an entry with its traditional character (e.g. 學 배울 학).
// Ignore cross-references, incomplete glosses and fallback kana saved in older cards.
private val gloss = Regex("""(?:\p{IsHan}\s+)?([가-힣]+(?:\s+[가-힣]+)*\s[가-힣])""")

internal fun glossCandidates(meanings: String): List<String> =
    meanings.split(',', '·').mapNotNull { gloss.matchEntire(it.trim())?.groupValues?.get(1) }.distinct()

// Select by whole headword. A reading appropriate to 行く cannot be extended to 銀行.
private val textbookGlosses = mapOf(
    "送る" to "보낼 송", "食べる" to "먹을 식", "行く" to "다닐 행",
    "見る" to "볼 견", "読む" to "읽을 독", "書く" to "쓸 서",
    "借りる" to "빌릴 차", "寝る" to "잠잘 침", "歩く" to "걸을 보",
    "開く" to "열 개", "開ける" to "열 개", "探す" to "찾을 탐",
    "撮る" to "사진찍을 촬", "降る" to "내릴 강", "来る" to "올 래",
    "机" to "책상 궤", "鍵" to "열쇠 건", "庭" to "뜰 정", "海" to "바다 해",
    "駅" to "역말집 역", "歯" to "이 치", "時" to "때 시", "水" to "물 수",
    "言う" to "말씀 언", "話す" to "말할 화", "大きい" to "클 대",
    "前" to "앞 전", "静か" to "조용할 정", "早い" to "이를 조", "町" to "시가 정",
    "好き" to "좋을 호", "楽しい" to "즐거울 락", "お茶" to "차 차",
)

// Compounds are keyed by both the word and the selected character.
private val compounds = mapOf(
    "旅行" to mapOf("旅" to "나그네 려", "行" to "다닐 행"),
    "電車" to mapOf("電" to "전기 전", "車" to "수레 차"),
    "電話" to mapOf("電" to "전기 전", "話" to "말할 화"),
    "音楽" to mapOf("音" to "소리 음", "楽" to "풍류 악"),
    "便利" to mapOf("便" to "편할 편", "利" to "편리할 리"),
    "今年" to mapOf("年" to "해 년"),
    "来年" to mapOf("来" to "올 래", "年" to "해 년"),
    "担当" to mapOf("担" to "질 담"),
    "週末" to mapOf("週" to "주일 주"),
    "散歩" to mapOf("歩" to "걸을 보"),
    "大学" to mapOf("大" to "클 대"),
    "図書館" to mapOf("書" to "글 서"),
    "友達" to mapOf("友" to "벗 우"),
    "手紙" to mapOf("手" to "손 수"),
    "新聞" to mapOf("新" to "새 신"),
    "留学" to mapOf("留" to "머무를 류"),
    "説明" to mapOf("説" to "말씀 설"),
    "中止" to mapOf("止" to "그칠 지"),
)

private val send = Regex("보[내낸낼냄냅냈]")

internal fun contextualGloss(glyph: String, usage: Usage, meanings: String): String? {
    if (glyph.codePointCount(0, glyph.length) != 1 || (glyph !in usage.lemma && glyph !in usage.surface)) return null
    val candidates = glossCandidates(meanings)
    val word = usage.lemma.removeSuffix("する").removeSuffix("だ")
    val meaning = usage.meaning.trim()
    // These everyday senses are missing from the bundled hanja table.
    if (glyph == "荷" && word in setOf("荷物", "荷造り", "手荷物")) return "짐 하"
    if (glyph == "物" && word in setOf("荷物", "手荷物", "買い物", "食べ物", "飲み物")) return "물건 물"
    if (glyph == "飲" && word in setOf("飲む", "飲み物")) return "마실 음"
    if (glyph == "強" && word == "勉強") return "강할 강"

    candidates.singleOrNull()?.let { return it }
    if (word == "送る" && !send.containsMatchIn(meaning) && !send.containsMatchIn(usage.baseMeaning.orEmpty())) return null
    val selected = compounds[word]?.get(glyph) ?: textbookGlosses[word]?.takeIf { glyph in word }
    if (selected in candidates) return selected

    // Only a single-character headword can safely inherit the entire Korean noun.
    return if (word == glyph) candidates.singleOrNull {
        it.substringBeforeLast(' ') == meaning
    } else null
}
