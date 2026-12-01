package com.controlehoras.app

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import com.controlehoras.app.auth.AuthApi
import com.controlehoras.app.auth.AuthRepository
import com.controlehoras.app.auth.BiometricRepository
import com.controlehoras.app.auth.SessionApi
import com.controlehoras.app.core.network.BearerInterceptor
import com.controlehoras.app.core.network.SessionAuthenticator
import com.controlehoras.app.core.network.buildRetrofit
import com.controlehoras.app.core.session.SessionManager
import com.controlehoras.app.core.storage.AesGcmCipher
import com.controlehoras.app.core.storage.SessionStore
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import java.io.File
import javax.crypto.KeyGenerator

/** Real network stack (OkHttp + Retrofit + MockWebServer) with a DataStore backed by a temp file. */
class SessionFixture(tempDir: File) {
    val server = MockWebServer()
    val store: SessionStore
    val manager: SessionManager
    val repository: AuthRepository
    val vault = FakeBiometricVault()
    val biometric: BiometricRepository
    val authedClient: OkHttpClient
    val authedRetrofit by lazy { buildRetrofit(authedClient, server.url("/")) }

    init {
        val key = KeyGenerator.getInstance("AES").apply { init(256) }.generateKey()
        store = SessionStore(
            PreferenceDataStoreFactory.create(produceFile = { File(tempDir, "session.preferences_pb") }),
            AesGcmCipher { key },
        )
        val plain = OkHttpClient()
        val authApi = buildRetrofit(plain, server.url("/")).create(AuthApi::class.java)
        manager = SessionManager(store, authApi)
        authedClient = plain.newBuilder()
            .addInterceptor(BearerInterceptor(manager))
            .authenticator(SessionAuthenticator(manager))
            .build()
        val sessionApi = authedRetrofit.create(SessionApi::class.java)
        repository = AuthRepository(authApi, sessionApi, manager)
        biometric = BiometricRepository(authApi, sessionApi, vault, manager)
    }

    fun shutdown() = server.shutdown()
}

fun authJson(token: String, refreshToken: String = "refresh-$token", role: String = "USER") =
    """{"success":true,"message":"ok","data":{"token":"$token","refreshToken":"$refreshToken",""" +
        """"accessTokenExpiresAt":"2026-01-01T00:00:00Z","refreshTokenExpiresAt":"2026-02-01T00:00:00Z",""" +
        """"userId":"u1","name":"Ana","email":"ana@example.com","role":"$role"}}"""

fun jsonResponse(code: Int, body: String) = MockResponse().setResponseCode(code)
    .setHeader("Content-Type", "application/json").setBody(body)
