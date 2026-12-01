package com.controlehoras.app.core.storage

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import com.controlehoras.app.core.session.SessionUser
import com.controlehoras.app.core.session.UserRole
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import javax.crypto.KeyGenerator

private val user = SessionUser("id-1", "Ana Souza", "ana@example.com", UserRole.MANAGER)

class EncryptedSessionStoreTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val key = KeyGenerator.getInstance("AES").apply { init(256) }.generateKey()
    private val cipher = AesGcmCipher { key }

    private fun store(file: File) = SessionStore(
        PreferenceDataStoreFactory.create(produceFile = { file }),
        cipher,
    )

    @Test
    fun `cipher round trips and uses a fresh IV each time`() {
        val a = cipher.encrypt("refresh-secret")
        val b = cipher.encrypt("refresh-secret")
        assertNotEquals(a, b)
        assertEquals("refresh-secret", cipher.decrypt(a))
    }

    @Test
    fun `stored file never contains the token or user data in clear text`() = runTest {
        val file = File(folder.root, "session.preferences_pb")
        store(file).save(user, "super-secret-refresh-token")
        val raw = String(file.readBytes(), Charsets.ISO_8859_1)
        assertFalse(raw.contains("super-secret-refresh-token"))
        assertFalse(raw.contains("ana@example.com"))
        assertFalse(raw.contains("Ana Souza"))
    }

    @Test
    fun `read returns what was saved and keeps the refresh token when none is provided`() = runTest {
        val sut = store(File(folder.root, "a.preferences_pb"))
        sut.save(user, "refresh-1")
        sut.save(user.copy(name = "Ana"), null)
        assertEquals(StoredSession("refresh-1", user.copy(name = "Ana")), sut.read())
    }

    @Test
    fun `undecryptable data is wiped instead of crashing`() = runTest {
        val file = File(folder.root, "b.preferences_pb")
        store(file).save(user, "refresh-1")
        val otherKey = KeyGenerator.getInstance("AES").apply { init(256) }.generateKey()
        // A second DataStore on the same file is illegal in one process, so reopen a copy ("app restart").
        val copy = File(folder.root, "b-copy.preferences_pb").also { file.copyTo(it) }
        val sut = SessionStore(PreferenceDataStoreFactory.create(produceFile = { copy }), AesGcmCipher { otherKey })
        assertNull(sut.read())
        assertNull(sut.read())
    }

    @Test
    fun `clear removes everything`() = runTest {
        val sut = store(File(folder.root, "c.preferences_pb"))
        sut.save(user, "refresh-1")
        sut.clear()
        assertNull(sut.read())
    }
}
