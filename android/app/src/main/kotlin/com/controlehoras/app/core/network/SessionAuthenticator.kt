package com.controlehoras.app.core.network

import com.controlehoras.app.core.session.SessionManager
import kotlinx.coroutines.runBlocking
import okhttp3.Authenticator
import okhttp3.Interceptor
import okhttp3.Request
import okhttp3.Response
import okhttp3.Route
import javax.inject.Inject

private const val AUTH_PATH_PREFIX = "/api/auth/"

/** Attaches the in-memory access token to every request. */
class BearerInterceptor @Inject constructor(private val session: SessionManager) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val token = session.accessToken ?: return chain.proceed(chain.request())
        return chain.proceed(chain.request().withBearer(token))
    }
}

/**
 * Handles 401s: one shared refresh for any number of concurrent calls (serialized by
 * [SessionManager.refreshIfStale]) and at most one retry per request.
 */
class SessionAuthenticator @Inject constructor(private val session: SessionManager) : Authenticator {
    override fun authenticate(route: Route?, response: Response): Request? {
        if (response.request.url.encodedPath.startsWith(AUTH_PATH_PREFIX)) return null
        if (response.priorResponse?.code == 401) return null
        val sentToken = response.request.header("Authorization")?.removePrefix("Bearer ")
        val token = try {
            runBlocking { session.refreshIfStale(sentToken) }
        } catch (_: ApiException) {
            null // transport failure: keep the session, let the original 401 surface
        } ?: return null
        return response.request.withBearer(token)
    }
}

private fun Request.withBearer(token: String): Request =
    newBuilder().header("Authorization", "Bearer $token").build()
