package com.controlehoras.app.auth

import com.controlehoras.app.core.network.ApiEnvelope
import com.controlehoras.app.core.network.Authenticated
import com.controlehoras.app.core.network.Plain
import com.controlehoras.app.core.session.AuthData
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
import retrofit2.Retrofit
import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.POST
import retrofit2.http.Path
import javax.inject.Singleton

@Serializable
data class LoginRequest(val email: String, val password: String)

@Serializable
data class RegisterRequest(val name: String, val email: String, val password: String)

@Serializable
data class RefreshRequest(val refreshToken: String)

@Serializable
data class LogoutRequest(val refreshToken: String)

/** Device credential created by the API; the secret is shown once and must never be logged. */
@Serializable
data class BiometricCredential(val credentialId: String, val credentialSecret: String, val email: String) {
    override fun toString() = "BiometricCredential(credentialId=$credentialId, credentialSecret=<redacted>)"
}

@Serializable
data class BiometricLoginRequest(val email: String, val credentialId: String, val credentialSecret: String) {
    override fun toString() = "BiometricLoginRequest(credentialId=$credentialId, credentialSecret=<redacted>)"
}

/** Routes that run without a session; served by the plain client (no token, no authenticator). */
interface AuthApi {
    @POST("api/auth/mobile/login")
    suspend fun login(@Body body: LoginRequest): ApiEnvelope<AuthData>

    @POST("api/auth/mobile/register")
    suspend fun register(@Body body: RegisterRequest): ApiEnvelope<AuthData>

    @POST("api/auth/mobile/refresh")
    suspend fun refresh(@Body body: RefreshRequest): ApiEnvelope<AuthData>

    @POST("api/auth/mobile/biometric-login")
    suspend fun biometricLogin(@Body body: BiometricLoginRequest): ApiEnvelope<AuthData>
}

/** Auth routes that need the bearer token (logout revokes the access token too). */
interface SessionApi {
    @POST("api/auth/mobile/logout")
    suspend fun logout(@Body body: LogoutRequest): ApiEnvelope<JsonElement>

    @POST("api/auth/mobile/biometric-credentials")
    suspend fun createBiometricCredential(): ApiEnvelope<BiometricCredential>

    @DELETE("api/auth/mobile/biometric-credentials/{credentialId}")
    suspend fun revokeBiometricCredential(@Path("credentialId") credentialId: String): ApiEnvelope<JsonElement>
}

@Module
@InstallIn(SingletonComponent::class)
object AuthApiModule {
    @Provides
    @Singleton
    fun authApi(@Plain retrofit: Retrofit): AuthApi = retrofit.create(AuthApi::class.java)

    @Provides
    @Singleton
    fun sessionApi(@Authenticated retrofit: Retrofit): SessionApi = retrofit.create(SessionApi::class.java)
}
