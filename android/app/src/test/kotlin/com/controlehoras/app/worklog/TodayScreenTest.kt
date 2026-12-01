package com.controlehoras.app.worklog

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import com.controlehoras.app.core.network.ApiJson
import com.controlehoras.app.core.network.ApiEnvelope
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class TodayScreenTest {
    @get:Rule
    val compose = createComposeRule()

    private val actions = mutableListOf<WorkLogAction>()

    private fun show(json: String) {
        val dashboard = ApiJson.decodeFromString<ApiEnvelope<DashboardDto>>(json).data
        compose.setContent { TodayContent(TodayUiState(loading = false, dashboard = dashboard), { actions += it }, {}) }
    }

    @Test
    fun `PAUSE_OR_EXIT shows Em jornada with exit and pause only`() {
        show(dashboardJson("PAUSE_OR_EXIT", logs = """{"id":"1","entryAt":"2026-01-05T11:30:00Z"}"""))
        compose.onNodeWithTag("journey-state").assertTextContains("Em jornada", substring = true)
        compose.onNodeWithTag("action-exit").assertIsDisplayed()
        compose.onNodeWithTag("action-pause").assertIsDisplayed()
        compose.onNodeWithTag("action-lunch").assertIsDisplayed()
        compose.onNodeWithTag("action-entry").assertDoesNotExist()
        compose.onNodeWithTag("action-resume").assertDoesNotExist()
        compose.onNodeWithTag("action-pause").performClick()
        assertEquals(listOf(WorkLogAction.PAUSE), actions)
    }

    @Test
    fun `RESUME after pause shows Em pausa and only the resume action`() {
        show(dashboardJson("RESUME", logs = """{"id":"1","entryAt":"2026-01-05T11:30:00Z","exitAt":"2026-01-05T13:00:00Z","closeReason":"PAUSE"}"""))
        compose.onNodeWithTag("journey-state").assertTextContains("Em pausa", substring = true)
        compose.onNodeWithTag("action-resume").assertIsDisplayed()
        compose.onNodeWithTag("action-exit").assertDoesNotExist()
        compose.onNodeWithTag("action-entry").assertDoesNotExist()
    }

    @Test
    fun `RESUME after lunch shows Em almoco`() {
        show(dashboardJson("RESUME", logs = """{"id":"1","entryAt":"2026-01-05T11:30:00Z","exitAt":"2026-01-05T15:00:00Z","closeReason":"LUNCH"}"""))
        compose.onNodeWithTag("journey-state").assertTextContains("Em almoço", substring = true)
    }

    @Test
    fun `day off holiday warns there is no workload`() {
        show(dashboardJson("ENTRY", holiday = """{"name":"Confraternização Universal","dayOff":true,"kind":"HOLIDAY"}"""))
        compose.onNodeWithTag("holiday-notice", useUnmergedTree = true).assertExists()
        compose.onNodeWithText("hoje não há carga de trabalho prevista", substring = true).assertIsDisplayed()
        compose.onNodeWithTag("action-entry").assertIsDisplayed()
    }

    @Test
    fun `unconfigured schedule hides every action`() {
        show(dashboardJson("ENTRY", configured = false))
        compose.onNodeWithText("Jornada não configurada").assertIsDisplayed()
        compose.onNodeWithTag("action-entry").assertDoesNotExist()
    }
}
