package com.controlehoras.app.navigation

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import com.controlehoras.app.auth.AuthFormState
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Mirrors authScreens.test.js: validation, API error shown on the login, login <-> register navigation. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class AuthScreensTest {
    @get:Rule
    val compose = createComposeRule()

    private val logins = mutableListOf<Pair<String, String>>()
    private val registrations = mutableListOf<Triple<String, String, String>>()

    private val biometricLogins = mutableListOf<String>()

    private fun show(form: AuthFormState = AuthFormState(), biometricEmail: String? = null) = compose.setContent {
        AuthNavigation(
            form = form,
            onLogin = { email, password -> logins += email to password },
            onRegister = { name, email, password -> registrations += Triple(name, email, password) },
            onClearError = {},
            biometricEmail = biometricEmail,
            onBiometricLogin = { biometricLogins += it },
        )
    }

    @Test
    fun `empty login shows required errors and does not submit`() {
        show()
        compose.onNodeWithTag("login-submit").performClick()
        compose.onNodeWithText("Informe o e-mail.").assertIsDisplayed()
        compose.onNodeWithText("Informe a senha.").assertIsDisplayed()
        assertEquals(0, logins.size)
    }

    @Test
    fun `valid login submits the typed credentials`() {
        show()
        compose.onNodeWithText("E-mail").performTextInput("ana@example.com")
        compose.onNodeWithText("Senha").performTextInput("Senha123")
        compose.onNodeWithTag("login-submit").performClick()
        assertEquals(listOf("ana@example.com" to "Senha123"), logins)
    }

    @Test
    fun `credential error from the API stays on the login screen`() {
        show(AuthFormState(error = "E-mail ou senha inválidos."))
        compose.onNodeWithText("E-mail ou senha inválidos.").assertIsDisplayed()
        compose.onNodeWithText("Criar uma conta").assertIsDisplayed()
    }

    @Test
    fun `navigates to register and back`() {
        show()
        compose.onNodeWithText("Criar uma conta").performClick()
        compose.mainClock.advanceTimeBy(1_000)
        compose.onNodeWithTag("register-submit").assertIsDisplayed()
        compose.onNodeWithText("Já tenho conta").performScrollTo().performClick()
        compose.mainClock.advanceTimeBy(1_000) // let the pop transition finish
        compose.onNodeWithTag("register-submit").assertDoesNotExist()
        compose.onNodeWithText("Acesse com o e-mail e a senha da sua conta.").assertIsDisplayed()
    }

    @Test
    fun `register validates the password rules`() {
        show()
        compose.onNodeWithText("Criar uma conta").performClick()
        compose.onNodeWithText("Nome").performTextInput("Ana")
        compose.onNodeWithText("E-mail").performTextInput("ana@example.com")
        compose.onNodeWithText("Senha").performTextInput("abc")
        compose.onNodeWithTag("register-submit").performClick()
        compose.onNodeWithText("Mínimo de 8 caracteres.").assertIsDisplayed()
        assertEquals(0, registrations.size)
    }

    @Test
    fun `biometric button is hidden when biometric login is unavailable`() {
        show()
        compose.onNodeWithTag("login-biometric").assertDoesNotExist()
    }

    @Test
    fun `biometric button prefills the saved email and starts the biometric login`() {
        show(biometricEmail = "ana@example.com")
        compose.onNodeWithTag("login-biometric").performScrollTo().performClick()
        assertEquals(listOf("ana@example.com"), biometricLogins)
        assertEquals(0, logins.size)
    }
}
