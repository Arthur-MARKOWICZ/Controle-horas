package com.controlehoras.app

import com.controlehoras.app.core.biometric.BiometricException
import com.controlehoras.app.core.biometric.BiometricFailure
import com.controlehoras.app.core.biometric.BiometricMetadata
import com.controlehoras.app.core.biometric.BiometricVault

/** In-memory vault: no Keystore, no prompt. [promptCount] counts how many times the user was asked. */
class FakeBiometricVault(var available: Boolean = true) : BiometricVault {
    var metadata: BiometricMetadata? = null
    var secret: String? = null
    var promptCount = 0
    var invalidated = false
    var saveFailure: BiometricException? = null

    override fun isAvailable() = available

    override suspend fun metadata() = metadata

    override suspend fun save(metadata: BiometricMetadata, secret: String) {
        promptCount++
        saveFailure?.let { throw it }
        this.metadata = metadata
        this.secret = secret
    }

    override suspend fun readSecret(): String {
        promptCount++
        if (invalidated || secret == null) {
            clear()
            throw BiometricException(BiometricFailure.INVALIDATED, "invalidated")
        }
        return secret!!
    }

    override suspend fun clear() {
        metadata = null
        secret = null
    }
}
