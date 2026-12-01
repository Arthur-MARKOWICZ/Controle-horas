package com.controlehoras.app.outsideschedule

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class OutsideScheduleScreenTest {
    @get:Rule
    val compose = createComposeRule()

    @Test
    fun `empty list shows the empty state`() {
        compose.setContent { OutsideScheduleContent(OutsideScheduleUiState(loading = false), {}, {}) }
        compose.onNodeWithTag("outside-empty").assertIsDisplayed()
    }

    @Test
    fun `list shows days with a load more button`() {
        val state = OutsideScheduleUiState(
            loading = false,
            days = listOf(OutsideScheduleDayDto("2026-07-12", 300)),
            total = 2,
        )
        var more = 0
        compose.setContent { OutsideScheduleContent(state, {}, { more++ }) }
        compose.onNodeWithTag("outside-day-2026-07-12").assertIsDisplayed()
        compose.onNodeWithTag("outside-empty").assertDoesNotExist()
        compose.onNodeWithTag("outside-more").performClick()
        assertEquals(1, more)
    }

    @Test
    fun `403 from the API is shown and not the empty state`() {
        compose.setContent { OutsideScheduleContent(OutsideScheduleUiState(loading = false, error = "Only administrators and managers can recalculate hour banks"), {}, {}) }
        compose.onNodeWithTag("outside-error").assertIsDisplayed()
        compose.onNodeWithTag("outside-empty").assertDoesNotExist()
    }
}
