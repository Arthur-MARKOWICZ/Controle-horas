package com.controlehoras.app.auth

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp

private const val MIN_PASSWORD_LENGTH = 8
private val LETTER_AND_DIGIT = Regex("^(?=.*[A-Za-z])(?=.*\\d).+$")

internal fun passwordError(password: String): String? = when {
    password.isEmpty() -> "Informe a senha."
    password.length < MIN_PASSWORD_LENGTH -> "Mínimo de 8 caracteres."
    !LETTER_AND_DIGIT.matches(password) -> "Use ao menos uma letra e um número."
    else -> null
}

@Composable
fun RegisterScreen(
    form: AuthFormState,
    onRegister: (name: String, email: String, password: String) -> Unit,
    onNavigateBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var name by rememberSaveable { mutableStateOf("") }
    var email by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var showErrors by rememberSaveable { mutableStateOf(false) }
    val nameError = if (showErrors && name.isBlank()) "Informe seu nome." else null
    val emailError = if (showErrors && email.isBlank()) "Informe o e-mail." else null
    val passwordError = if (showErrors) passwordError(password) else null
    Column(
        modifier = modifier.fillMaxSize().systemBarsPadding().verticalScroll(rememberScrollState()).padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Text("Criar conta", style = MaterialTheme.typography.headlineMedium)
        Text(
            "A nova conta será administradora da empresa. Depois, em Usuários, você cria gestores e usuários da sua equipe.",
            style = MaterialTheme.typography.bodyMedium,
        )
        AuthField("Nome", name, { name = it }, nameError)
        AuthField("E-mail", email, { email = it }, emailError, KeyboardType.Email)
        AuthField("Senha", password, { password = it }, passwordError, isPassword = true)
        form.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        Button(
            onClick = {
                showErrors = true
                if (name.isNotBlank() && email.isNotBlank() && passwordError(password) == null) {
                    onRegister(name, email, password)
                }
            },
            enabled = !form.loading,
            modifier = Modifier.fillMaxWidth().testTag("register-submit"),
        ) { Text(if (form.loading) "Criando..." else "Criar conta") }
        TextButton(onClick = onNavigateBack, modifier = Modifier.fillMaxWidth()) { Text("Já tenho conta") }
    }
}
