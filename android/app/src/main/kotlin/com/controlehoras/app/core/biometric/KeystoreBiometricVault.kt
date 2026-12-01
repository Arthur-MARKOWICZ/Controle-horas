package com.controlehoras.app.core.biometric

import android.content.Context
import android.os.Build
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import androidx.biometric.BiometricManager
import androidx.biometric.BiometricManager.Authenticators.BIOMETRIC_STRONG
import com.controlehoras.app.core.network.ApiJson
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.security.GeneralSecurityException
import java.security.KeyStore
import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

private const val ANDROID_KEYSTORE = "AndroidKeyStore"
private const val KEY_ALIAS = "controle_horas_biometric_key"
private const val TRANSFORMATION = "AES/GCM/NoPadding"
private const val TAG_BITS = 128
private const val PREFS = "biometric_credential"

/**
 * [BiometricVault] backed by an Android Keystore AES key that requires a strong biometric for every
 * use and is invalidated when biometrics are enrolled or removed. Only the AES-GCM ciphertext and
 * the non-secret metadata are written to disk (app-private, excluded from backups).
 */
class KeystoreBiometricVault(
    private val context: Context,
    private val authenticator: CipherAuthenticator,
) : BiometricVault {
    private val prefs get() = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    override fun isAvailable(): Boolean =
        BiometricManager.from(context).canAuthenticate(BIOMETRIC_STRONG) == BiometricManager.BIOMETRIC_SUCCESS

    override suspend fun metadata(): BiometricMetadata? = withContext(Dispatchers.IO) {
        val raw = prefs.getString(METADATA, null) ?: return@withContext null
        runCatching { ApiJson.decodeFromString(BiometricMetadata.serializer(), raw) }.getOrNull()
            ?: run { wipe(); null }
    }

    override suspend fun save(metadata: BiometricMetadata, secret: String) {
        if (!isAvailable()) throw unavailable()
        wipe()
        val cipher = try {
            Cipher.getInstance(TRANSFORMATION).apply { init(Cipher.ENCRYPT_MODE, createKey()) }
        } catch (error: GeneralSecurityException) {
            throw BiometricException(BiometricFailure.FAILED, "Não foi possível proteger a credencial.", error)
        }
        val ready = authenticator.authenticate(cipher, "Confirme sua identidade para ativar o login biométrico")
        val encrypted = try {
            ready.doFinal(secret.toByteArray(Charsets.UTF_8))
        } catch (error: GeneralSecurityException) {
            throw BiometricException(BiometricFailure.FAILED, "Não foi possível proteger a credencial.", error)
        }
        withContext(Dispatchers.IO) {
            prefs.edit()
                .putString(CIPHERTEXT, Base64.getEncoder().encodeToString(encrypted))
                .putString(IV, Base64.getEncoder().encodeToString(ready.iv))
                .putString(METADATA, ApiJson.encodeToString(BiometricMetadata.serializer(), metadata))
                .commit()
        }
    }

    override suspend fun readSecret(): String {
        val stored = withContext(Dispatchers.IO) { prefs.getString(CIPHERTEXT, null) to prefs.getString(IV, null) }
        val (ciphertext, iv) = stored
        if (ciphertext == null || iv == null) throw invalidated()
        val cipher = try {
            val key = loadKey() ?: throw invalidated()
            Cipher.getInstance(TRANSFORMATION).apply {
                init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(TAG_BITS, Base64.getDecoder().decode(iv)))
            }
        } catch (error: KeyPermanentlyInvalidatedException) {
            throw invalidated(error)
        } catch (error: GeneralSecurityException) {
            throw invalidated(error)
        }
        val ready = authenticator.authenticate(cipher, "Confirme sua identidade para entrar no Controle de Horas")
        return try {
            String(ready.doFinal(Base64.getDecoder().decode(ciphertext)), Charsets.UTF_8)
        } catch (error: GeneralSecurityException) {
            throw invalidated(error)
        }
    }

    override suspend fun clear() = withContext(Dispatchers.IO) { wipe() }

    private fun wipe() {
        prefs.edit().clear().commit()
        runCatching { keyStore().deleteEntry(KEY_ALIAS) }
    }

    private suspend fun invalidated(cause: Throwable? = null): BiometricException {
        clear()
        return BiometricException(
            BiometricFailure.INVALIDATED,
            "A credencial biométrica foi invalidada. Entre com sua senha para ativá-la novamente.",
            cause,
        )
    }

    private fun unavailable() =
        BiometricException(BiometricFailure.UNAVAILABLE, "A biometria não está disponível neste dispositivo.")

    private fun keyStore() = KeyStore.getInstance(ANDROID_KEYSTORE).apply { load(null) }

    private fun loadKey(): SecretKey? = keyStore().getKey(KEY_ALIAS, null) as? SecretKey

    private fun createKey(): SecretKey {
        val builder = KeyGenParameterSpec.Builder(KEY_ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .setUserAuthenticationRequired(true)
            .setInvalidatedByBiometricEnrollment(true)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            // Timeout 0: authentication is required for every cryptographic operation.
            builder.setUserAuthenticationParameters(0, KeyProperties.AUTH_BIOMETRIC_STRONG)
        } else {
            @Suppress("DEPRECATION")
            builder.setUserAuthenticationValidityDurationSeconds(-1)
        }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, ANDROID_KEYSTORE)
            .apply { init(builder.build()) }
            .generateKey()
    }

    private companion object {
        const val CIPHERTEXT = "ciphertext"
        const val IV = "iv"
        const val METADATA = "metadata"
    }
}
