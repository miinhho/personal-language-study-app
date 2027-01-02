package io.github.miinhho.study.ui

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ShakeDetectorTest {
    @Test
    fun ignoresSustainedMotionAndSpacedImpactsThenDebouncesOneShake() {
        val detector = ShakeDetector()
        fun peak(ms: Long): Boolean {
            assertFalse(detector.sample(ms - 10, 1f))
            return detector.sample(ms, 9f)
        }
        for (ms in 0L..600L step 20) assertFalse(detector.sample(ms, 9f))
        assertFalse(peak(900))
        assertFalse(peak(1_800))
        assertFalse(peak(1_960))
        assertTrue(peak(2_150))
        for (ms in 2_300L..3_900L step 100) assertFalse(peak(ms))
        assertFalse(peak(4_500))
        assertFalse(peak(4_650))
        assertTrue(peak(4_800))
    }
}
