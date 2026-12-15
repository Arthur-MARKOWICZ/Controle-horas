package com.controlehoras.app.more

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import com.controlehoras.app.core.session.SessionUser
import com.controlehoras.app.core.session.UserRole
import com.controlehoras.app.navigation.Routes
import com.controlehoras.app.navigation.managementEntries
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class MoreScreenTest {
    @get:Rule
    val compose = createComposeRule()

    private val opened = mutableListOf<String>()

    private fun show(role: UserRole) = compose.setContent {
        MoreScreen(SessionUser("u1", "Ana", "ana@example.com", role), { opened += it }, {})
    }

    @Test
    fun `routes follow what the API allows for each role`() {
        assertEquals(emptyList<String>(), managementEntries(UserRole.USER).map { it.route })
        assertEquals(listOf(Routes.USERS, Routes.OUTSIDE_SCHEDULE), managementEntries(UserRole.MANAGER).map { it.route })
        assertEquals(
            listOf(Routes.USERS, Routes.IMPORTS, Routes.ADJUSTMENTS, Routes.OUTSIDE_SCHEDULE),
            managementEntries(UserRole.ADMIN).map { it.route },
        )
    }

    @Test
    fun `even a regular user can open the justifications`() {
        show(UserRole.USER)
        compose.onNodeWithTag("more-${Routes.JUSTIFICATIONS}").performClick()
        assertEquals(listOf(Routes.JUSTIFICATIONS), opened)
    }

    @Test
    fun `regular user sees no management entries`() {
        show(UserRole.USER)
        Routes.run { listOf(USERS, IMPORTS, ADJUSTMENTS, OUTSIDE_SCHEDULE) }.forEach {
            compose.onNodeWithTag("more-$it").assertDoesNotExist()
        }
        compose.onNodeWithText("Sair").assertExists()
    }

    @Test
    fun `manager sees users and outside-schedule only`() {
        show(UserRole.MANAGER)
        compose.onNodeWithTag("more-${Routes.USERS}").assertExists()
        compose.onNodeWithTag("more-${Routes.OUTSIDE_SCHEDULE}").assertExists()
        compose.onNodeWithTag("more-${Routes.IMPORTS}").assertDoesNotExist()
        compose.onNodeWithTag("more-${Routes.ADJUSTMENTS}").assertDoesNotExist()
    }

    @Test
    fun `admin sees all four and opens one`() {
        show(UserRole.ADMIN)
        compose.onNodeWithTag("more-${Routes.IMPORTS}").assertExists()
        compose.onNodeWithTag("more-${Routes.ADJUSTMENTS}").assertExists()
        compose.onNodeWithTag("more-${Routes.USERS}").performClick()
        assertEquals(listOf(Routes.USERS), opened)
    }
}
