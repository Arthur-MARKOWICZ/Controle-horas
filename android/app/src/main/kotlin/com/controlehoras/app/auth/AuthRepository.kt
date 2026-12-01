package com.controlehoras.app.auth

import com.controlehoras.app.core.network.ApiEnvelope
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.network.apiCall
import com.controlehoras.app.core.network.requireData
import com.controlehoras.app.core.session.AuthData
import com.controlehoras.app.core.session.SessionManager
import com.controlehoras.app.core.session.SessionUser
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.withContext
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class AuthRepository @Inject constructor(
    private val authApi: AuthApi,
    private val sessionApi: SessionApi,
    private val session: SessionManager,
) {
    suspend fun login(email: String, password: String): SessionUser =
        authenticate { authApi.login(LoginRequest(email.trim(), password)) }

    suspend fun register(name: String, email: String, password: String): SessionUser =
        authenticate { authApi.register(RegisterRequest(name.trim(), email.trim(), password)) }

    /** Revokes the session on the API when possible, but always wipes local data, even offline. */
    suspend fun logout() {
        try {
            session.refreshToken()?.let { refreshToken ->
                apiCall { sessionApi.logout(LogoutRequest(refreshToken)) }
            }
        } catch (_: ApiException) {
            // Best effort: local cleanup below is what protects the user.
        } finally {
            withContext(NonCancellable) { session.clear() }
        }
    }

    private suspend fun authenticate(call: suspend () -> ApiEnvelope<AuthData>): SessionUser {
        val data = apiCall { call() }.requireData()
        session.start(data)
        return data.toUser()
    }
}
