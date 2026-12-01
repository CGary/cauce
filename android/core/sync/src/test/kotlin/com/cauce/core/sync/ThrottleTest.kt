package com.cauce.core.sync

import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ThrottleTest {
    @Test
    fun `allows before any mark`() {
        assertTrue(Throttle(60_000).wouldAllow(5))
    }

    @Test
    fun `blocks inside the window and allows from its end`() {
        val throttle = Throttle(60_000)
        throttle.mark(1_000)

        assertFalse(throttle.wouldAllow(1_000))
        assertFalse(throttle.wouldAllow(60_999))
        assertTrue(throttle.wouldAllow(61_000))
    }

    @Test
    fun `a newer mark restarts the window`() {
        val throttle = Throttle(60_000)
        throttle.mark(0)
        throttle.mark(50_000)

        assertFalse(throttle.wouldAllow(70_000))
        assertTrue(throttle.wouldAllow(110_000))
    }

    @Test
    fun `a reading older than the mark is not trusted to block`() {
        val throttle = Throttle(60_000)
        throttle.mark(100_000)

        assertTrue(throttle.wouldAllow(10))
    }
}
