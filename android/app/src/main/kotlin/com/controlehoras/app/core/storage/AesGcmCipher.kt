package com.controlehoras.app.core.storage

import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** AES-256-GCM. Output is Base64(iv || ciphertext+tag); a fresh random IV is used per call. */
class AesGcmCipher(private val key: () -> SecretKey) {
    fun encrypt(plainText: String): String {
        // The Android Keystore rejects a caller-provided IV when encrypting; it generates the IV itself.
        val cipher = Cipher.getInstance(TRANSFORMATION).apply { init(Cipher.ENCRYPT_MODE, key()) }
        return Base64.getEncoder().encodeToString(cipher.iv + cipher.doFinal(plainText.toByteArray(Charsets.UTF_8)))
    }

    /** Throws [java.security.GeneralSecurityException] if the data was tampered with or the key changed. */
    fun decrypt(encoded: String): String {
        val bytes = Base64.getDecoder().decode(encoded)
        val cipher = Cipher.getInstance(TRANSFORMATION).apply {
            init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(TAG_BITS, bytes.copyOfRange(0, IV_BYTES)))
        }
        return String(cipher.doFinal(bytes, IV_BYTES, bytes.size - IV_BYTES), Charsets.UTF_8)
    }

    private companion object {
        const val TRANSFORMATION = "AES/GCM/NoPadding"
        const val IV_BYTES = 12
        const val TAG_BITS = 128
    }
}
