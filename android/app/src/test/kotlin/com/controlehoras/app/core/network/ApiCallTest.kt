package com.controlehoras.app.core.network

import kotlinx.coroutines.test.runTest
import kotlinx.serialization.Serializable
import okhttp3.OkHttpClient
import okhttp3.ResponseBody
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Test
import retrofit2.http.GET
import retrofit2.http.Streaming

@Serializable
private data class Ping(val value: String)

private interface TestApi {
    @GET("api/ping")
    suspend fun ping(): ApiEnvelope<Ping>

    @Streaming
    @GET("api/file")
    suspend fun file(): ResponseBody
}

class ApiCallTest {
    private val server = MockWebServer()
    private lateinit var api: TestApi

    @Before
    fun setUp() {
        server.start()
        api = buildRetrofit(OkHttpClient(), server.url("/")).create(TestApi::class.java)
    }

    @After
    fun tearDown() = server.shutdown()

    private fun json(code: Int, body: String) = MockResponse().setResponseCode(code)
        .setHeader("Content-Type", "application/json").setBody(body)

    @Test
    fun `unwraps data from a successful envelope`() = runTest {
        server.enqueue(json(200, """{"success":true,"message":"ok","data":{"value":"pong"},"extra":1}"""))
        assertEquals("pong", apiCall { api.ping() }.requireData().value)
    }

    @Test
    fun `maps a domain error to ApiException with status and translated message`() = runTest {
        server.enqueue(json(401, """{"success":false,"message":"Invalid email or password","data":null}"""))
        try {
            apiCall { api.ping() }
            fail("expected ApiException")
        } catch (error: ApiException) {
            assertEquals(401, error.httpStatus)
            assertEquals("Invalid email or password", error.rawMessage)
            assertEquals("E-mail ou senha inválidos.", error.message)
            assertFalse(error.isNetworkError)
        }
    }

    @Test
    fun `parses the JSON error body of a download`() = runTest {
        server.enqueue(json(404, """{"success":false,"message":"No data for the period","data":null}"""))
        try {
            apiCall { api.file() }
            fail("expected ApiException")
        } catch (error: ApiException) {
            assertEquals(404, error.httpStatus)
            assertEquals("No data for the period", error.message)
        }
    }

    @Test
    fun `a binary download succeeds untouched`() = runTest {
        server.enqueue(MockResponse().setBody("PDFBYTES"))
        assertEquals("PDFBYTES", apiCall { api.file() }.string())
    }

    @Test
    fun `non JSON error body falls back to the status code`() = runTest {
        server.enqueue(MockResponse().setResponseCode(502).setBody("<html>Bad gateway</html>"))
        try {
            apiCall { api.ping() }
            fail("expected ApiException")
        } catch (error: ApiException) {
            assertEquals(502, error.httpStatus)
            assertTrue(error.message!!.contains("502"))
        }
    }

    @Test
    fun `unsuccessful envelope with 200 is a domain error`() = runTest {
        server.enqueue(json(200, """{"success":false,"message":"Nope","data":null}"""))
        try {
            apiCall { api.ping() }.requireData()
            fail("expected ApiException")
        } catch (error: ApiException) {
            assertEquals("Nope", error.message)
            assertNull(error.httpStatus)
        }
    }

    @Test
    fun `transport failure is a network error`() = runTest {
        server.shutdown()
        try {
            apiCall { api.ping() }
            fail("expected ApiException")
        } catch (error: ApiException) {
            assertTrue(error.isNetworkError)
            assertEquals("Não foi possível conectar ao servidor.", error.message)
        }
    }
}
