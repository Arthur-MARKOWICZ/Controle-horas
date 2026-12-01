package com.controlehoras.app.core.biometric

import androidx.biometric.BiometricManager.Authenticators.BIOMETRIC_STRONG
import androidx.biometric.BiometricPrompt
import androidx.core.content.ContextCompat
import androidx.fragment.app.FragmentActivity
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import android.content.Context
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import javax.crypto.Cipher
import javax.inject.Inject
import javax.inject.Singleton
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/** Shows the biometric prompt bound to [cipher] and returns the cipher unlocked by the user. */
fun interface CipherAuthenticator {
    suspend fun authenticate(cipher: Cipher, title: String): Cipher
}

/** [CipherAuthenticator] backed by `BiometricPrompt`; needs the visible activity, attached by `MainActivity`. */
@Singleton
class PromptCipherAuthenticator @Inject constructor() : CipherAuthenticator {
    @Volatile
    private var activity: FragmentActivity? = null

    fun attach(activity: FragmentActivity) {
        this.activity = activity
    }

    fun detach(activity: FragmentActivity) {
        if (this.activity === activity) this.activity = null
    }

    override suspend fun authenticate(cipher: Cipher, title: String): Cipher = withContext(Dispatchers.Main.immediate) {
        val host = activity ?: throw BiometricException(BiometricFailure.UNAVAILABLE, "A biometria não está disponível agora.")
        suspendCancellableCoroutine { continuation ->
            val prompt = BiometricPrompt(
                host,
                ContextCompat.getMainExecutor(host),
                object : BiometricPrompt.AuthenticationCallback() {
                    override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) {
                        val unlocked = result.cryptoObject?.cipher
                        if (unlocked != null) {
                            continuation.resume(unlocked)
                        } else {
                            continuation.resumeWithException(
                                BiometricException(BiometricFailure.FAILED, "A autenticação biométrica não foi concluída."),
                            )
                        }
                    }

                    override fun onAuthenticationError(errorCode: Int, errString: CharSequence) {
                        val cancelled = errorCode == BiometricPrompt.ERROR_USER_CANCELED ||
                            errorCode == BiometricPrompt.ERROR_NEGATIVE_BUTTON ||
                            errorCode == BiometricPrompt.ERROR_CANCELED
                        continuation.resumeWithException(
                            BiometricException(
                                if (cancelled) BiometricFailure.CANCELLED else BiometricFailure.FAILED,
                                if (cancelled) "Autenticação biométrica cancelada." else "A autenticação biométrica não foi concluída.",
                            ),
                        )
                    }
                },
            )
            val info = BiometricPrompt.PromptInfo.Builder()
                .setTitle(title)
                .setNegativeButtonText("Cancelar")
                .setAllowedAuthenticators(BIOMETRIC_STRONG)
                .build()
            prompt.authenticate(info, BiometricPrompt.CryptoObject(cipher))
            continuation.invokeOnCancellation { prompt.cancelAuthentication() }
        }
    }
}

@Module
@InstallIn(SingletonComponent::class)
object BiometricModule {
    @Provides
    @Singleton
    fun vault(@ApplicationContext context: Context, authenticator: PromptCipherAuthenticator): BiometricVault =
        KeystoreBiometricVault(context, authenticator)
}
