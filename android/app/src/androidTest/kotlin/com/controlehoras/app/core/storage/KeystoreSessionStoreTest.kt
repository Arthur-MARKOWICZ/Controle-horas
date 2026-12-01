package com.controlehoras.app.core.storage

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import androidx.test.platform.app.InstrumentationRegistry
import com.controlehoras.app.core.session.SessionUser
import com.controlehoras.app.core.session.UserRole
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test
import java.io.File

/** Task 2.2: with the real Android Keystore, nothing readable reaches disk. Needs a device or emulator. */
class KeystoreSessionStoreTest {
    @Test
    fun nothingIsWrittenInClearText() = runBlocking {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val file = File(context.cacheDir, "instrumented-session.preferences_pb").apply { delete() }
        val store = SessionStore(
            PreferenceDataStoreFactory.create(produceFile = { file }),
            AesGcmCipher { androidKeystoreKey("controle_horas_test_key") },
        )
        val user = SessionUser("id-1", "Ana Souza", "ana@example.com", UserRole.USER)
        store.save(user, "super-secret-refresh-token")

        val raw = String(file.readBytes(), Charsets.ISO_8859_1)
        assertFalse(raw.contains("super-secret-refresh-token"))
        assertFalse(raw.contains("ana@example.com"))
        assertEquals("super-secret-refresh-token", store.read()?.refreshToken)
    }
}
