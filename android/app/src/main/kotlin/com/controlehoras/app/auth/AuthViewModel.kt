package com.controlehoras.app.auth

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.controlehoras.app.core.biometric.BiometricException
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.session.AuthState
import com.controlehoras.app.core.session.SessionManager
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class AuthFormState(val loading: Boolean = false, val error: String? = null)

/**
 * [loginEmail] is non-null when biometric login can be used now. [offerActivation] asks the signed-in
 * user to enable it; [activationError] is shown in that offer when enabling fails.
 */
data class BiometricUiState(
    val loginEmail: String? = null,
    val offerActivation: Boolean = false,
    val activating: Boolean = false,
    val activationError: String? = null,
)

/** Session-wide ViewModel (activity scoped): restores the session on start and drives login/register/logout. */
@HiltViewModel
class AuthViewModel @Inject constructor(
    private val repository: AuthRepository,
    private val biometric: BiometricRepository,
    private val session: SessionManager,
) : ViewModel() {
    val authState: StateFlow<AuthState> = session.state

    private val _form = MutableStateFlow(AuthFormState())
    val form: StateFlow<AuthFormState> = _form.asStateFlow()

    private val _biometric = MutableStateFlow(BiometricUiState())
    val biometricState: StateFlow<BiometricUiState> = _biometric.asStateFlow()

    init {
        viewModelScope.launch {
            session.restore()
            refreshBiometric()
        }
    }

    fun login(email: String, password: String) = submit("Não foi possível entrar.") {
        repository.login(email, password)
        val offer = biometric.canOfferActivation()
        _biometric.update { it.copy(offerActivation = offer, activationError = null) }
    }

    fun loginWithBiometrics(email: String) = submit("A autenticação biométrica não foi concluída.") {
        try {
            biometric.login(email)
        } finally {
            refreshBiometric()
        }
    }

    fun enableBiometrics() {
        val email = (authState.value as? AuthState.Authenticated)?.user?.email ?: return
        if (_biometric.value.activating) return
        _biometric.update { it.copy(activating = true, activationError = null) }
        viewModelScope.launch {
            try {
                biometric.enable(email)
                _biometric.update { it.copy(activating = false, offerActivation = false) }
            } catch (error: ApiException) {
                failActivation(error.message)
            } catch (error: BiometricException) {
                failActivation(error.message)
            }
            refreshBiometric()
        }
    }

    fun dismissBiometricOffer() = _biometric.update { it.copy(offerActivation = false, activationError = null) }

    fun register(name: String, email: String, password: String) =
        submit("Não foi possível criar a conta.") { repository.register(name, email, password) }

    fun logout() {
        viewModelScope.launch {
            biometric.revokeAndClear() // needs the access token, so it runs before the session is revoked
            repository.logout()
            refreshBiometric()
        }
    }

    fun clearError() = _form.update { it.copy(error = null) }

    private fun submit(fallbackMessage: String, block: suspend () -> Unit) {
        if (_form.value.loading) return
        _form.value = AuthFormState(loading = true)
        viewModelScope.launch {
            _form.value = try {
                block()
                AuthFormState()
            } catch (error: ApiException) {
                AuthFormState(error = error.message?.takeIf { it.isNotBlank() } ?: fallbackMessage)
            } catch (error: BiometricException) {
                AuthFormState(error = error.message?.takeIf { it.isNotBlank() } ?: fallbackMessage)
            }
        }
    }

    private fun failActivation(message: String?) = _biometric.update {
        it.copy(activating = false, activationError = message ?: "Não foi possível ativar o login biométrico.")
    }

    private suspend fun refreshBiometric() {
        val email = biometric.loginEmail()
        _biometric.update { it.copy(loginEmail = email) }
    }
}
