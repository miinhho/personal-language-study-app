package io.github.miinhho.study.practice

import io.github.miinhho.study.model.Practice

// Artwork aliases never create categories or change the delivered labels and filters.
internal enum class CoverMotif {
    BUS, RAIL, TRAVEL, COFFEE, MEAL, SHOP, WORK, STUDY, HEALTH, HOME, FRIENDS, LEISURE, SERVICES, DIALOGUE;

    companion object {
        fun match(category: String): CoverMotif = when (category.trim().lowercase()) {
            "일상", "집안일", "home" -> HOME
            "교통", "여행·이동", "기차", "전철", "지하철", "철도", "電車", "train" -> RAIL
            "카페·식당", "카페", "커피", "음료", "カフェ", "coffee" -> COFFEE
            "친구·관계", "친구", "관계", "약속", "友達", "friend" -> FRIENDS
            "업무", "직장", "회사", "회의", "会議", "office", "business" -> WORK
            "쇼핑", "환불", "교환", "買い物", "shopping" -> SHOP
            "버스", "시내버스", "공항버스", "정류장", "バス", "bus" -> BUS
            "여행·숙박", "공항", "비행기", "호텔", "숙박", "여행", "空港", "travel" -> TRAVEL
            "식당", "식사", "음식", "요리", "食事", "restaurant" -> MEAL
            "학교·학습", "평생 교육", "교육", "도서관", "학교", "학습", "学校", "library" -> STUDY
            "건강·진료", "건강 관리", "건강", "약국", "병원", "진료", "病院", "clinic" -> HEALTH
            "취미·여가" -> LEISURE
            "생활 서비스" -> SERVICES
            else -> DIALOGUE
        }
    }
}

internal data class CoverScene(val motif: CoverMotif, val japanese: Boolean)

internal fun Practice.coverScene() = CoverScene(CoverMotif.match(category), lang == "ja")
