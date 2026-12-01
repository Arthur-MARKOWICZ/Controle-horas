package com.controlehoras.app.core.network

import com.controlehoras.app.SessionFixture
import com.controlehoras.app.authJson
import com.controlehoras.app.core.session.AuthData
import com.controlehoras.app.core.session.AuthState
import com.controlehoras.app.core.session.UserRole
import com.controlehoras.app.jsonResponse
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.Serializable
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import retrofit2.http.GET
import retrofit2.http.POST
import java.util.concurrent.atomic.AtomicInteger

@Serializable
private data class Item(val name: String)

private interface DataApi {
    @GET("api/data")
    suspend fun data(): ApiEnvelope<Item>

    @POST("api/auth/mobile/logout")
    suspend fun authRoute(): ApiEnvelope<Item>
}

class SessionAuthenticatorTest {
    @get:Rule
    val folder = TemporaryFolder()
    private lateinit var fixture: SessionFixture
    private lateinit var api: DataApi
    private val refreshCalls = AtomicInteger()
    private val dataCalls = AtomicInteger()

    private val signedIn = AuthData("old", "refresh-old", userId = "u1", name = "Ana", email = "ana@example.com", role = UserRole.USER)

    @Before
    fun setUp() {
        fixture = SessionFixture(folder.root)
        fixture.server.start()
        api = fixture.authedRetrofit.create(DataApi::class.java)
        runBlocking { fixture.manager.start(signedIn) }
    }

    @After
    fun tearDown() = fixture.shutdown()

    private fun dispatch(refresh: (RecordedRequest) -> MockResponse, data: (RecordedRequest) -> MockResponse) {
        fixture.server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse = when (request.path) {
                "/api/auth/mobile/refresh" -> { refreshCalls.incrementAndGet(); refresh(request) }
                "/api/data" -> { dataCalls.incrementAndGet(); data(request) }
                else -> MockResponse().setResponseCode(401)
            }
        }
    }

    private val okData = jsonResponse(200, """{"success":true,"message":"ok","data":{"name":"x"}}""")
    private val expired = jsonResponse(401, """{"success":false,"message":"Access token is invalid or expired"}""")

    @Test
    fun `three parallel 401s trigger one refresh and each request is retried with the new token`() = runBlocking {
        dispatch(
            refresh = { Thread.sleep(300); jsonResponse(200, authJson("new")) }, // keeps the other 401s queued behind the lock
            data = { if (it.getHeader("Authorization") == "Bearer new") okData else expired },
        )

        val results = (1..3).map { async(Dispatchers.IO) { api.data() } }.awaitAll()

        assertTrue(results.all { it.data?.name == "x" })
        assertEquals(1, refreshCalls.get())
        assertEquals(6, dataCalls.get()) // 3 originals + 3 retries
        assertEquals("new", fixture.manager.accessToken)
        assertEquals("refresh-new", fixture.store.read()?.refreshToken)
    }

    @Test
    fun `a request is retried at most once`() = runBlocking {
        dispatch(refresh = { jsonResponse(200, authJson("new")) }, data = { expired })
        try {
            api.data()
            fail("expected 401")
        } catch (error: retrofit2.HttpException) {
            assertEquals(401, error.code())
        }
        assertEquals(1, refreshCalls.get())
        assertEquals(2, dataCalls.get())
    }

    @Test
    fun `rejected refresh wipes the local session`() = runBlocking {
        dispatch(
            refresh = { jsonResponse(401, """{"success":false,"message":"Refresh token is invalid or expired"}""") },
            data = { expired },
        )
        try {
            apiCall { api.data() }
            fail("expected ApiException")
        } catch (error: ApiException) {
            assertEquals(401, error.httpStatus)
        }
        assertEquals(AuthState.Unauthenticated, fixture.manager.state.value)
        assertNull(fixture.manager.accessToken)
        assertNull(fixture.store.read())
    }

    @Test
    fun `network failure while refreshing keeps the stored session`() = runBlocking {
        dispatch(refresh = { MockResponse().setSocketPolicy(okhttp3.mockwebserver.SocketPolicy.DISCONNECT_AT_START) }, data = { expired })
        try {
            apiCall { api.data() }
            fail("expected ApiException")
        } catch (_: ApiException) {
        }
        assertNotNull(fixture.store.read())
        assertTrue(fixture.manager.state.value is AuthState.Authenticated)
    }

    @Test
    fun `401 on an auth route never triggers a refresh`() = runBlocking {
        dispatch(refresh = { jsonResponse(200, authJson("new")) }, data = { okData })
        try {
            api.authRoute()
            fail("expected 401")
        } catch (error: retrofit2.HttpException) {
            assertEquals(401, error.code())
        }
        assertEquals(0, refreshCalls.get())
    }

    @Test
    fun `access token is attached to requests`() = runBlocking {
        var sent: String? = null
        dispatch(refresh = { error("no refresh") }, data = { sent = it.getHeader("Authorization"); okData })
        api.data()
        assertEquals("Bearer old", sent)
    }
}
