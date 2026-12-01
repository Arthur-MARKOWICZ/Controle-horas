package com.controlehoras.app.auth

import com.controlehoras.app.core.biometric.BiometricException
import com.controlehoras.app.core.biometric.BiometricFailure
import com.controlehoras.app.core.biometric.BiometricMetadata
import com.controlehoras.app.core.biometric.BiometricVault
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.network.apiCall
import com.controlehoras.app.core.network.requireData
import com.controlehoras.app.core.session.SessionManager
import com.controlehoras.app.core.session.SessionUser
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.withContext
import javax.inject.Inject
import javax.inject.Singleton

/** Biometric login by device credential: activation, login (credential for a normal session) and revocation. */
@Singleton
class BiometricRepository @Inject constructor(
    private val authApi: AuthApi,
    private val sessionApi: SessionApi,
    private val vault: BiometricVault,
    private val session: SessionManager,
) {
    /** E-mail of the saved credential when biometric login can be used right now, else null. */
    suspend fun loginEmail(): String? = vault.metadata()?.email?.takeIf { vault.isAvailable() }

    /** Offer activation only when the device supports it and no credential is saved yet. */
    suspend fun canOfferActivation(): Boolean = vault.isAvailable() && vault.metadata() == null

    /** Creates the credential on the API and protects its secret; revokes it again if saving fails. */
    suspend fun enable(email: String) {
        val credential = apiCall { sessionApi.createBiometricCredential() }.requireData()
        try {
            vault.save(BiometricMetadata(credential.credentialId, normalize(email.ifBlank { credential.email })), credential.credentialSecret)
        } catch (error: Throwable) {
            withContext(NonCancellable) {
                vault.clear()
                try {
                    apiCall { sessionApi.revokeBiometricCredential(credential.credentialId) }
                } catch (_: ApiException) {
                    // Best effort: the credential is useless without its secret anyway.
                }
            }
            throw error
        }
    }

    suspend fun login(email: String): SessionUser {
        val metadata = vault.metadata()
        if (metadata == null || !vault.isAvailable()) {
            throw BiometricException(BiometricFailure.UNAVAILABLE, "O login biométrico não está disponível.")
        }
        if (normalize(email) != normalize(metadata.email)) {
            throw BiometricException(BiometricFailure.EMAIL_MISMATCH, "O e-mail informado não corresponde à conta biométrica salva.")
        }
        val secret = try {
            vault.readSecret()
        } catch (error: BiometricException) {
            if (error.reason == BiometricFailure.INVALIDATED) vault.clear()
            throw error
        }
        val data = try {
            apiCall { authApi.biometricLogin(BiometricLoginRequest(metadata.email, metadata.credentialId, secret)) }.requireData()
        } catch (error: ApiException) {
            if (error.httpStatus == 401) vault.clear()
            throw error
        }
        session.start(data)
        return data.toUser()
    }

    /** Logout step: revokes the credential on the API when possible and always wipes it locally. */
    suspend fun revokeAndClear() {
        try {
            vault.metadata()?.let { metadata ->
                apiCall { sessionApi.revokeBiometricCredential(metadata.credentialId) }
            }
        } catch (_: ApiException) {
            // Best effort: the local wipe below is what protects the user.
        } finally {
            withContext(NonCancellable) { vault.clear() }
        }
    }

    private fun normalize(email: String) = email.trim().lowercase()
}
