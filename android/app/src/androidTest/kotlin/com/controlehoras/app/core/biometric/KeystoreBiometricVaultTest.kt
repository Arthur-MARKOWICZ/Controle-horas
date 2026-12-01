package com.controlehoras.app.core.biometric

import android.security.keystore.KeyInfo
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import java.security.KeyStore
import javax.crypto.SecretKey
import javax.crypto.SecretKeyFactory

/**
 * Needs a device or emulator with an enrolled strong biometric (the key cannot be created without one).
 * Checks the key flags; the prompt itself and the invalidation on enrollment change are manual (task 3.3).
 */
class KeystoreBiometricVaultTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext
    private val vault = KeystoreBiometricVault(context) { _, _ -> error("no prompt in this test") }

    @Test
    fun keyRequiresBiometricAndIsInvalidatedByEnrollment() = runBlocking {
        assumeTrue(vault.isAvailable())
        vault.clear()
        // The prompt is unreachable here, so saving stops at the authenticator after the key exists.
        runCatching { vault.save(BiometricMetadata("c", "e@example.com"), "secret") }

        val key = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
            .getKey("controle_horas_biometric_key", null) as SecretKey
        val info = SecretKeyFactory.getInstance(key.algorithm, "AndroidKeyStore").getKeySpec(key, KeyInfo::class.java) as KeyInfo
        assertTrue(info.isUserAuthenticationRequired)
        assertTrue(info.isInvalidatedByBiometricEnrollment)
        assertNull(vault.metadata())
        vault.clear()
        assertEquals(null, vault.metadata())
    }
}
