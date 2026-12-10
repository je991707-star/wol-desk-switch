package com.wol.rouse

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class HostViewModelPolicyTest {
    @Test
    fun coldStartWithoutActiveJobAlwaysProbesImmediately() {
        assertTrue(
            HostViewModel.shouldStartHealthPollImmediately(
                hasActiveJob = false,
                forceImmediate = false,
            ),
        )
    }

    @Test
    fun activeJobIsNotInterruptedByNonForcedSettingsEmission() {
        assertFalse(
            HostViewModel.shouldStartHealthPollImmediately(
                hasActiveJob = true,
                forceImmediate = false,
            ),
        )
    }

    @Test
    fun forcedRefreshRestartsBothIdleAndActiveJobsImmediately() {
        assertTrue(
            HostViewModel.shouldStartHealthPollImmediately(
                hasActiveJob = false,
                forceImmediate = true,
            ),
        )
        assertTrue(
            HostViewModel.shouldStartHealthPollImmediately(
                hasActiveJob = true,
                forceImmediate = true,
            ),
        )
    }
}
