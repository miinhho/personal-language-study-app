package io.github.miinhho.study.practice

import io.github.miinhho.study.model.Practice

// These hints choose artwork only. Unknown categories retain their original names and filters.
internal enum class CoverMotif(vararg val hints: String) {
    BUS("버스", "정류장", "バス", "bus"),
    RAIL("기차", "전철", "지하철", "막차", "승강장", "승차권", "철도", "電車", "train"),
    TRAVEL("공항", "비행기", "호텔", "여행", "이동", "교통", "空港", "travel"),
    COFFEE("카페", "커피", "음료", "라테", "カフェ", "coffee"),
    MEAL("식당", "식사", "점심", "저녁 예약", "메뉴", "라멘", "음식", "요리", "食事", "restaurant"),
    SHOP("쇼핑", "환불", "교환", "계산대", "가게", "영수증", "買い物", "shopping"),
    WORK("업무", "직장", "회사", "사무실", "회의", "발표", "会議", "office"),
    STUDY("도서관", "수업", "공부", "학교", "학습", "독서", "学校", "library"),
    HEALTH("약국", "병원", "진료", "건강", "처방", "病院", "clinic"),
    HOME("일상", "늦잠", "빨래", "집안일", "거실", "집에서", "home"),
    FRIENDS("친구", "관계", "만남", "약속", "友達", "friend"),
    DIALOGUE;

    companion object {
        fun match(text: String): CoverMotif? =
            entries.firstOrNull { motif -> motif.hints.any { text.contains(it, ignoreCase = true) } }
    }
}

internal data class CoverScene(val motif: CoverMotif, val japanese: Boolean, val skyX: Int, val evening: Boolean)

internal fun Practice.coverScene(): CoverScene {
    val motif = CoverMotif.match(title) ?: CoverMotif.match(situation)
        ?: tags.firstNotNullOfOrNull { CoverMotif.match(it) } ?: CoverMotif.match(category) ?: CoverMotif.DIALOGUE
    // Keep this independent of recommendation rank, local time and process lifetime.
    val seed = 31 * id.hashCode() + situation.hashCode()
    val evening = listOf("막차", "저녁", "야간", "밤", "심야").any { it in title || it in situation }
    return CoverScene(motif, lang == "ja", 114 + Math.floorMod(seed, 41), evening)
}
