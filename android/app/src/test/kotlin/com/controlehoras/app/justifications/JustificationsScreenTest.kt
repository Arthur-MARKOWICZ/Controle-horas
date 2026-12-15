package com.controlehoras.app.justifications

import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextClearance
import androidx.compose.ui.test.performTextInput
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class JustificationsScreenTest {
    @get:Rule
    val compose = createComposeRule()

    private val approved = mutableListOf<Pair<String, String>>()
    private val rejected = mutableListOf<String>()
    private var submitted = 0

    private fun show(state: JustificationsUiState, canDecide: Boolean) = compose.setContent {
        JustificationsContent(
            state, canDecide, {}, {}, {}, { submitted++ }, { id, minutes -> approved += id to minutes }, { rejected += it },
        )
    }

    /** The list is lazy: bring an item into composition before asserting on it. */
    private fun scrollTo(matcher: androidx.compose.ui.test.SemanticsMatcher) =
        compose.onNodeWithTag("justifications-list").performScrollToNode(matcher)

    private val pending = JustificationDto("p1", "u1", "Ana", "2026-07-13", "consulta", 120)

    @Test
    fun `employees never see the team queue`() {
        show(JustificationsUiState(loading = false, pending = listOf(pending)), canDecide = false)
        compose.onNodeWithText("Pendentes da equipe").assertDoesNotExist()
        scrollTo(hasText("Você ainda não enviou justificativas."))
        compose.onNodeWithText("Você ainda não enviou justificativas.").assertExists()
    }

    @Test
    fun `a manager adjusts the minutes before approving and can reject`() {
        show(JustificationsUiState(loading = false, pending = listOf(pending)), canDecide = true)
        scrollTo(hasTestTag("approve-minutes-p1"))
        compose.onNodeWithTag("approve-minutes-p1").performTextClearance()
        compose.onNodeWithTag("approve-minutes-p1").performTextInput("90")
        compose.onNodeWithTag("approve-p1").performClick()
        compose.onNodeWithTag("reject-p1").performClick()
        assertEquals(listOf("p1" to "90"), approved)
        assertEquals(listOf("p1"), rejected)
    }

    @Test
    fun `own justifications show the status and the credited minutes`() {
        val own = pending.copy(id = "o1", status = "APPROVED", approvedMinutes = 90)
        show(JustificationsUiState(loading = false, own = listOf(own)), canDecide = false)
        scrollTo(hasTestTag("own-o1"))
        compose.onNodeWithText("13/07/2026 · Aprovada").assertExists()
        compose.onNodeWithText("Pedido: 2h00 · Abonado: 1h30").assertExists()
    }

    @Test
    fun `the submit button sends the form`() {
        show(JustificationsUiState(loading = false), canDecide = false)
        compose.onNodeWithTag("justification-submit").performClick()
        assertEquals(1, submitted)
    }
}
