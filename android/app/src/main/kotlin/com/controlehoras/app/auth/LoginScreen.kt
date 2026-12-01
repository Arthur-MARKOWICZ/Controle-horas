package com.controlehoras.app.auth

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.material3.OutlinedButton
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.systemBarsPadding

@Composable
fun LoginScreen(
    form: AuthFormState,
    onLogin: (email: String, password: String) -> Unit,
    onNavigateToRegister: () -> Unit,
    modifier: Modifier = Modifier,
    biometricEmail: String? = null,
    onBiometricLogin: (email: String) -> Unit = {},
) {
    var email by rememberSaveable { mutableStateOf("") }
    LaunchedEffect(biometricEmail) { if (email.isBlank() && biometricEmail != null) email = biometricEmail }
    var password by rememberSaveable { mutableStateOf("") }
    var showErrors by rememberSaveable { mutableStateOf(false) }
    Column(
        modifier = modifier.fillMaxSize().systemBarsPadding().verticalScroll(rememberScrollState()).padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Text("Entrar", style = MaterialTheme.typography.headlineMedium)
        Text("Acesse com o e-mail e a senha da sua conta.", style = MaterialTheme.typography.bodyMedium)
        AuthField("E-mail", email, { email = it }, if (showErrors) requiredError(email, "Informe o e-mail.") else null, KeyboardType.Email)
        AuthField("Senha", password, { password = it }, if (showErrors) requiredError(password, "Informe a senha.") else null, isPassword = true)
        form.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        Button(
            onClick = {
                showErrors = true
                if (email.isNotBlank() && password.isNotEmpty()) onLogin(email, password)
            },
            enabled = !form.loading,
            modifier = Modifier.fillMaxWidth().testTag("login-submit"),
        ) { Text(if (form.loading) "Entrando..." else "Entrar") }
        // Hidden when the device has no biometrics or no credential is saved.
        if (biometricEmail != null) {
            OutlinedButton(
                onClick = {
                    showErrors = true
                    if (email.isNotBlank()) onBiometricLogin(email)
                },
                enabled = !form.loading,
                modifier = Modifier.fillMaxWidth().testTag("login-biometric"),
            ) { Text("Entrar com digital ou Face ID") }
        }
        TextButton(onClick = onNavigateToRegister, modifier = Modifier.fillMaxWidth()) { Text("Criar uma conta") }
    }
}

private fun requiredError(value: String, message: String): String? = if (value.isBlank()) message else null
