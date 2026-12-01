package com.controlehoras.app.core.session

import com.controlehoras.app.auth.AuthApi
import com.controlehoras.app.auth.RefreshRequest
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.network.apiCall
import com.controlehoras.app.core.network.requireData
import com.controlehoras.app.core.storage.SessionStore
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import javax.inject.Inject
import javax.inject.Singleton

/**
 * Single owner of the session. The access token lives only in memory; the refresh token and the
 * user are persisted encrypted by [SessionStore].
 */
@Singleton
class SessionManager @Inject constructor(
    private val store: SessionStore,
    private val authApi: AuthApi,
) {
    private val refreshMutex = Mutex()
    private val _state = MutableStateFlow<AuthState>(AuthState.Loading)
    val state: StateFlow<AuthState> = _state.asStateFlow()

    @Volatile
    var accessToken: String? = null
        private set

    /** Stores the result of a successful login, register or refresh. */
    suspend fun start(data: AuthData) {
        store.save(data.toUser(), data.refreshToken)
        accessToken = data.token
        _state.value = AuthState.Authenticated(data.toUser())
    }

    suspend fun refreshToken(): String? = store.read()?.refreshToken

    /**
     * Returns a usable access token, refreshing at most once for any number of concurrent callers.
     * [staleToken] is the token the failed request carried: if another caller already replaced it,
     * that newer token is returned without a second refresh.
     *
     * Returns null when the API rejects the refresh token (the session is cleared). Throws
     * [ApiException] on transport failure, keeping the stored session for a later attempt.
     */
    suspend fun refreshIfStale(staleToken: String?): String? = refreshMutex.withLock {
        accessToken?.takeIf { it != staleToken }?.let { return it }
        val stored = store.read() ?: run {
            clear()
            return null
        }
        try {
            val data = apiCall { authApi.refresh(RefreshRequest(stored.refreshToken)) }.requireData()
            start(data)
            data.token
        } catch (error: ApiException) {
            if (error.isNetworkError) throw error
            clear()
            null
        }
    }

    /** Opens the app: renews the access token from the stored refresh token, if any. */
    suspend fun restore() {
        val token = try {
            refreshIfStale(null)
        } catch (_: ApiException) {
            null
        }
        if (token == null) _state.value = AuthState.Unauthenticated
    }

    /** Drops every local session datum. */
    suspend fun clear() {
        accessToken = null
        store.clear()
        _state.value = AuthState.Unauthenticated
    }
}
