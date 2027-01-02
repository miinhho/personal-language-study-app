package io.github.miinhho.study.kanji

import io.github.miinhho.study.model.Usage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ContextGlossTest {
    private fun word(lemma: String, meaning: String, surface: String = lemma) =
        Usage(0, surface.length, surface, lemma, "", meaning)

    @Test fun picksTheMeaningForTheInflectedWordRatherThanTheFirstCandidate() {
        val send = "가질 송, 활쏘기 능통할 송, 보낼 송, 줄 송"
        assertEquals("보낼 송", contextualGloss("送", word("送る", "보냈어요", "送りました"), send))
        for (meaning in listOf("보낼게요", "보냅니다", "보냄")) {
            assertEquals("보낼 송", contextualGloss("送", word("送る", meaning), send))
        }
        val abbreviated = word("送る", "전송해요").copy(baseMeaning = "보내다")
        assertEquals("보낼 송", contextualGloss("送", abbreviated, send))
        assertEquals("다닐 행", contextualGloss("行", word("行く", "가요", "行きます"), "시장 항 · 다닐 행, 행실 행"))
        assertEquals("먹을 식", contextualGloss("食", word("食べる", "먹은", "食べた"), "밥 먹일 사 · 밥 식, 먹을 식"))
    }

    @Test fun stripsTraditionalPrefixesAndSeparatesTheTwoCharactersOfACompound() {
        val student = word("学生", "학생")
        assertEquals("배울 학", contextualGloss("学", student, "學 배울 학 · 배울 학"))
        assertEquals("날 생", contextualGloss("生", student, "날 생"))
        val music = word("音楽", "음악")
        assertEquals("풍류 악", contextualGloss("楽", music, "樂 즐거울 락 · 樂 풍류 악, 즐길 악"))
        assertEquals("소리 음", contextualGloss("音", music, "편지 음, 소리 음"))
    }

    @Test fun textbookCompoundsRespectTheSelectedGlyphAndItsSense() {
        val next = word("来年", "내년")
        assertEquals("올 래", contextualGloss("来", next, "來 올 내 · 來 올 래"))
        assertEquals("해 년", contextualGloss("年", next, "해 년 · 해 년, 나이 년"))
        assertEquals("편리할 리", contextualGloss("利", word("便利だ", "편리하다"), "이로울 리, 편리할 리"))
        assertNull(contextualGloss("本", word("本", "책"), "밑 본, 근본 본"))
    }

    @Test fun missingLuggageSenseDoesNotBecomeALotus() {
        val flowers = "연 하, 연꽃 하"
        assertEquals("짐 하", contextualGloss("荷", word("荷物", "짐"), flowers))
        assertEquals("짐 하", contextualGloss("荷", word("荷造り", "짐 싸기"), flowers))
        assertEquals("물건 물", contextualGloss("物", word("荷物", "짐"), "만물 물, 무리 물"))
        assertNull(contextualGloss("荷", word("出荷", "출하"), flowers))
    }

    @Test fun unresolvedSensesAndFallbackStringsDoNotBecomeAnswers() {
        assertNull(contextualGloss("行", word("銀行", "은행"), "시장 항, 다닐 행"))
        assertNull(contextualGloss("送", word("送る", "배웅하다"), "가질 송, 보낼 송"))
        assertNull(contextualGloss("時", word("学生", "학생"), "때 시"))
        assertEquals(emptyList<String>(), glossCandidates("훈음 미등록 · か · 貓 猫와 同字, 강할"))
        assertEquals(listOf("손윗누이 자"), glossCandidates("姊의 俗字, 손윗누이 자"))
    }
}
