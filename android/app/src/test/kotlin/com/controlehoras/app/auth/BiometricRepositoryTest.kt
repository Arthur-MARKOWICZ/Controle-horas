package com.controlehoras.app.auth

import com.controlehoras.app.SessionFixture
import com.controlehoras.app.authJson
import com.controlehoras.app.core.biometric.BiometricException
import com.controlehoras.app.core.biometric.BiometricFailure
import com.controlehoras.app.core.biometric.BiometricMetadata
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.session.AuthState
import com.controlehoras.app.jsonResponse
import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.util.concurrent.CopyOnWriteArrayList

/** Characterization of localCredentialsService.test.js and the biometric parts of AuthContext.js. */
class BiometricRepositoryTest {
    @get:Rule
    val folder = TemporaryFolder()
    private lateinit var fixture: SessionFixture
    private val requests = CopyOnWriteArrayList<RecordedRequest>()
    private val credentialJson =
        """{"success":true,"message":"ok","data":{"credentialId":"cred-1","credentialSecret":"secret-value","email":"User@Example.com"}}"""
    private val ok = """{"success":true,"message":"ok","data":null}"""

    @Before
    fun setUp() {
        fixture = SessionFixture(folder.root)
        fixture.server.start()
    }

    @After
    fun tearDown() = fixture.shutdown()

    private fun respond(handler: (RecordedRequest) -> MockResponse) {
        fixture.server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                requests += request
                return handler(request)
            }
        }
    }

    private val saved = BiometricMetadata("cred-1", "user@example.com")

    private fun savedCredential() {
        fixture.vault.metadata = saved
        fixture.vault.secret = "secret-value"
    }

    @Test
    fun `enable creates the credential and stores the secret behind the vault with a normalized email`() = runBlocking {
        respond { jsonResponse(200, credentialJson) }

        fixture.biometric.enable("USER@example.com")

        assertEquals("POST /api/auth/mobile/biometric-credentials", requests.single().let { "${it.method} ${it.path}" })
        assertEquals(saved, fixture.vault.metadata)
        assertEquals("secret-value", fixture.vault.secret)
        assertEquals(1, fixture.vault.promptCount)
    }

    @Test
    fun `enable revokes the credential on the API when saving fails`() = runBlocking {
        respond { if (it.method == "POST") jsonResponse(200, credentialJson) else jsonResponse(200, ok) }
        fixture.vault.saveFailure = BiometricException(BiometricFailure.CANCELLED, "cancelled")

        val error = runCatching { fixture.biometric.enable("user@example.com") }.exceptionOrNull()

        assertEquals(BiometricFailure.CANCELLED, (error as BiometricException).reason)
        assertNull(fixture.vault.metadata)
        assertEquals("DELETE /api/auth/mobile/biometric-credentials/cred-1", requests.last().let { "${it.method} ${it.path}" })
    }

    @Test
    fun `login exchanges the credential for a normal session and prompts exactly once`() = runBlocking {
        savedCredential()
        respond { jsonResponse(200, authJson("access")) }

        val user = fixture.biometric.login(" USER@example.com ")

        assertEquals("ana@example.com", user.email)
        val request = requests.single()
        assertEquals("/api/auth/mobile/biometric-login", request.path)
        assertEquals(
            """{"email":"user@example.com","credentialId":"cred-1","credentialSecret":"secret-value"}""",
            request.body.readUtf8(),
        )
        assertEquals(1, fixture.vault.promptCount)
        assertEquals("access", fixture.manager.accessToken)
        assertEquals("refresh-access", fixture.store.read()?.refreshToken)
        assertTrue(fixture.manager.state.value is AuthState.Authenticated)
    }

    @Test
    fun `a different email is rejected before the secret is read or the network is used`() = runBlocking {
        savedCredential()
        respond { error("no request expected") }

        val error = runCatching { fixture.biometric.login("other@example.com") }.exceptionOrNull()

        assertEquals(BiometricFailure.EMAIL_MISMATCH, (error as BiometricException).reason)
        assertEquals(0, fixture.vault.promptCount)
        assertEquals(saved, fixture.vault.metadata)
        assertTrue(requests.isEmpty())
    }

    @Test
    fun `an invalidated credential is wiped and asks for the password`() = runBlocking {
        savedCredential()
        fixture.vault.invalidated = true
        respond { error("no request expected") }

        val error = runCatching { fixture.biometric.login("user@example.com") }.exceptionOrNull()

        assertEquals(BiometricFailure.INVALIDATED, (error as BiometricException).reason)
        assertNull(fixture.vault.metadata)
        assertNull(fixture.biometric.loginEmail())
        assertTrue(requests.isEmpty())
    }

    @Test
    fun `a 401 from the API wipes the local credential`() = runBlocking {
        savedCredential()
        respond { jsonResponse(401, """{"success":false,"message":"Biometric credentials are invalid"}""") }

        val error = runCatching { fixture.biometric.login("user@example.com") }.exceptionOrNull()

        assertEquals(401, (error as ApiException).httpStatus)
        assertNull(fixture.vault.metadata)
        assertNull(fixture.vault.secret)
    }

    @Test
    fun `a network failure keeps the credential for a later attempt`() = runBlocking {
        savedCredential()
        fixture.server.shutdown()

        val error = runCatching { fixture.biometric.login("user@example.com") }.exceptionOrNull()

        assertTrue((error as ApiException).isNetworkError)
        assertNotNull(fixture.vault.metadata)
    }

    @Test
    fun `biometric login is not offered when the device cannot use it`() = runBlocking {
        savedCredential()
        fixture.vault.available = false

        assertNull(fixture.biometric.loginEmail())
        assertEquals(false, fixture.biometric.canOfferActivation())
        val error = runCatching { fixture.biometric.login("user@example.com") }.exceptionOrNull()
        assertEquals(BiometricFailure.UNAVAILABLE, (error as BiometricException).reason)
    }

    @Test
    fun `activation is offered only when available and nothing is saved yet`() = runBlocking {
        assertEquals(true, fixture.biometric.canOfferActivation())
        savedCredential()
        assertEquals(false, fixture.biometric.canOfferActivation())
        assertEquals("user@example.com", fixture.biometric.loginEmail())
    }

    @Test
    fun `revokeAndClear revokes on the API and wipes the vault`() = runBlocking {
        savedCredential()
        respond { jsonResponse(200, ok) }

        fixture.biometric.revokeAndClear()

        assertEquals("DELETE /api/auth/mobile/biometric-credentials/cred-1", requests.single().let { "${it.method} ${it.path}" })
        assertNull(fixture.vault.metadata)
    }

    @Test
    fun `revokeAndClear wipes the vault even without network`() = runBlocking {
        savedCredential()
        fixture.server.shutdown()

        fixture.biometric.revokeAndClear()

        assertNull(fixture.vault.metadata)
        assertNull(fixture.vault.secret)
    }

    @Test
    fun `credential models never print the secret`() {
        assertTrue("secret-value" !in BiometricLoginRequest("e", "c", "secret-value").toString())
        assertTrue("secret-value" !in BiometricCredential("c", "secret-value", "e").toString())
    }
}
