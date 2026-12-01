package com.controlehoras.app.navigation

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.controlehoras.app.auth.AuthViewModel
import com.controlehoras.app.auth.BiometricUiState
import com.controlehoras.app.core.session.AuthState

/** Switches between loading, the auth graph and the signed-in graph from the session state. */
@Composable
fun AppRoot(viewModel: AuthViewModel = hiltViewModel()) {
    val authState by viewModel.authState.collectAsStateWithLifecycle()
    val biometric by viewModel.biometricState.collectAsStateWithLifecycle()
    val form by viewModel.form.collectAsStateWithLifecycle()
    when (val state = authState) {
        AuthState.Loading -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            CircularProgressIndicator()
        }
        AuthState.Unauthenticated -> AuthNavigation(
            form = form,
            onLogin = viewModel::login,
            onRegister = viewModel::register,
            onClearError = viewModel::clearError,
            biometricEmail = biometric.loginEmail,
            onBiometricLogin = viewModel::loginWithBiometrics,
        )
        is AuthState.Authenticated -> MainNavigation(user = state.user, onLogout = viewModel::logout)
    }
    if (biometric.offerActivation) {
        BiometricOfferDialog(biometric, onEnable = viewModel::enableBiometrics, onDismiss = viewModel::dismissBiometricOffer)
    }
}

@Composable
private fun BiometricOfferDialog(state: BiometricUiState, onEnable: () -> Unit, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Ativar login rápido?") },
        text = {
            Text(state.activationError ?: "Use sua digital ou Face ID para entrar mais rápido neste dispositivo.")
        },
        confirmButton = { TextButton(onClick = onEnable, enabled = !state.activating) { Text("Ativar") } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Agora não") } },
    )
}
