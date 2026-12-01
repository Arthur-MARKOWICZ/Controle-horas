package com.controlehoras.app.core.biometric

import kotlinx.serialization.Serializable

/** Non-secret data about the saved device credential; the secret lives only in the [BiometricVault]. */
@Serializable
data class BiometricMetadata(val credentialId: String, val email: String)

enum class BiometricFailure { UNAVAILABLE, INVALIDATED, EMAIL_MISMATCH, CANCELLED, FAILED }

/** User-facing (pt-BR) failure of the biometric flow. */
class BiometricException(val reason: BiometricFailure, message: String, cause: Throwable? = null) :
    Exception(message, cause)

/**
 * Keeps the biometric credential of this device. The secret is only readable after the user passes
 * a biometric prompt; changing the enrolled biometrics permanently invalidates it.
 */
interface BiometricVault {
    /** True when the device has biometric hardware and at least one enrolled biometric. */
    fun isAvailable(): Boolean

    suspend fun metadata(): BiometricMetadata?

    /** Prompts the user and stores [secret] protected by the biometric key. */
    suspend fun save(metadata: BiometricMetadata, secret: String)

    /**
     * Prompts the user and returns the secret. Throws [BiometricException] with
     * [BiometricFailure.INVALIDATED] (after wiping the vault) when the key no longer works.
     */
    suspend fun readSecret(): String

    suspend fun clear()
}
