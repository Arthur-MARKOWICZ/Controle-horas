package com.controlehoras.app.history

import com.controlehoras.app.SessionFixture
import com.controlehoras.app.core.session.AuthData
import com.controlehoras.app.core.session.UserRole
import com.controlehoras.app.jsonResponse
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import kotlinx.coroutines.withTimeout
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.RecordedRequest
import okio.Buffer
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

@OptIn(ExperimentalCoroutinesApi::class)
class HistoryViewModelTest {
    @get:Rule
    val folder = TemporaryFolder()
    private lateinit var fixture: SessionFixture
    private val requests = CopyOnWriteArrayList<RecordedRequest>()

    @Before
    fun setUp() {
        Dispatchers.setMain(UnconfinedTestDispatcher())
        fixture = SessionFixture(folder.newFolder("session")).also { it.server.start() }
    }

    @After
    fun tearDown() {
        fixture.shutdown()
        Dispatchers.resetMain()
    }

    private fun respond(handler: (RecordedRequest) -> MockResponse) {
        fixture.server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                requests += request
                return handler(request)
            }
        }
    }

    private fun page(vararg dates: String, total: Int, offset: Int) =
        dates.joinToString(",") { """{"date":"$it","workedMinutes":480,"balanceMinutes":0,"isComplete":true,"workLogs":[]}""" }.let {
            """{"success":true,"message":"ok","data":{"startDate":"2026-01-01","endDate":"2026-01-31","totalWorkedMinutes":960,""" +
                """"totalBalanceMinutes":0,"hourBankMinutes":0,"workedDayTotals":{"total":2,"inSchedule":2,"outsideSchedule":0},""" +
                """"days":[$it],"pagination":{"limit":10,"offset":$offset,"total":$total}}}"""
        }

    private fun viewModel(): HistoryViewModel {
        val api = fixture.authedRetrofit.create(HistoryApi::class.java)
        return HistoryViewModel(HistoryRepository(api, folder.newFolder("exports")))
    }

    private suspend fun HistoryViewModel.await(predicate: (HistoryUiState) -> Boolean) =
        withTimeout(5_000) { state.first(predicate) }

    @Test
    fun `first page loads then load more appends the next offset`() = runBlocking {
        respond {
            when (it.requestUrl?.queryParameter("offset")) {
                "0" -> jsonResponse(200, page("2026-01-02", "2026-01-03", total = 3, offset = 0))
                else -> jsonResponse(200, page("2026-01-04", total = 3, offset = 10))
            }
        }
        val vm = viewModel()
        val first = vm.await { it.days.size == 2 && !it.loading }
        assertTrue(first.hasMore)

        vm.loadMore()

        val all = vm.await { it.days.size == 3 && !it.loading }
        assertEquals(listOf("2026-01-02", "2026-01-03", "2026-01-04"), all.days.map { it.date })
        assertTrue(!all.hasMore)
        // The follow-up request continues after the rows already shown, with the page size the API expects.
        assertEquals("2", requests.last().requestUrl?.queryParameter("offset"))
        assertEquals("10", requests.last().requestUrl?.queryParameter("limit"))
    }

    @Test
    fun `invalid period is rejected locally`() = runBlocking {
        respond { jsonResponse(200, page(total = 0, offset = 0)) }
        val vm = viewModel()
        vm.await { !it.loading && it.summary != null }
        val before = requests.size

        vm.onStartDate("2026-02-10")
        vm.onEndDate("2026-02-01")
        vm.applyFilter()

        assertNotNull(vm.state.value.error)
        assertEquals(before, requests.size)
    }

    @Test
    fun `export downloads with the filter dates and offers the file to share`() = runBlocking {
        respond {
            if (it.path!!.startsWith("/api/history/export.pdf")) {
                MockResponse().setHeader("Content-Type", "application/pdf").setBody(Buffer().writeUtf8("%PDF-1.4 fake"))
            } else {
                jsonResponse(200, page(total = 0, offset = 0))
            }
        }
        val vm = viewModel()
        vm.await { it.summary != null && !it.loading }

        vm.export(ExportFormat.PDF)

        val done = vm.await { it.pendingShare != null }
        assertEquals("%PDF-1.4 fake", done.pendingShare!!.file.readText())
        assertEquals("application/pdf", done.pendingShare!!.mimeType)
        assertTrue(requests.last().path!!.contains("startDate=2026-"))
        vm.onShared()
        assertNull(vm.state.value.pendingShare)
    }

    @Test
    fun `export download is authenticated with the bearer token`() = runBlocking {
        fixture.manager.start(AuthData("access-token", "refresh-1", userId = "u1", name = "Ana", email = "ana@example.com", role = UserRole.USER))
        respond {
            if (it.path!!.startsWith("/api/history/export.xlsx")) {
                MockResponse().setHeader("Content-Type", ExportFormat.EXCEL.mimeType).setBody(Buffer().writeUtf8("xlsx-bytes"))
            } else {
                jsonResponse(200, page(total = 0, offset = 0))
            }
        }
        val vm = viewModel()
        vm.await { it.summary != null && !it.loading }

        vm.export(ExportFormat.EXCEL)

        vm.await { it.pendingShare != null }
        assertEquals("Bearer access-token", requests.single { it.path!!.startsWith("/api/history/export.xlsx") }.getHeader("Authorization"))
    }

    @Test
    fun `JSON error on download is shown as a message and no file is offered`() = runBlocking {
        respond {
            if (it.path!!.startsWith("/api/history/export.xlsx")) {
                jsonResponse(400, """{"success":false,"message":"Period is too large","data":null}""")
            } else {
                jsonResponse(200, page(total = 0, offset = 0))
            }
        }
        val vm = viewModel()
        vm.await { it.summary != null && !it.loading }

        vm.export(ExportFormat.EXCEL)

        val failed = vm.await { it.error != null && !it.exporting }
        assertEquals("Period is too large", failed.error)
        assertNull(failed.pendingShare)
    }

    @Test
    fun `200 with a JSON body is an error and not a file`() = runBlocking {
        respond {
            if (it.path!!.startsWith("/api/history/export.pdf")) {
                jsonResponse(200, """{"success":false,"message":"Export unavailable","data":null}""")
            } else {
                jsonResponse(200, page(total = 0, offset = 0))
            }
        }
        val vm = viewModel()
        vm.await { it.summary != null && !it.loading }

        vm.export(ExportFormat.PDF)

        assertEquals("Export unavailable", vm.await { it.error != null && !it.exporting }.error)
        assertNull(vm.state.value.pendingShare)
    }

    @Test
    fun `a justified day exposes the credited minutes sent by the API`() {
        val day = com.controlehoras.app.core.network.ApiJson.decodeFromString<HistoryDayDto>(
            """{"date":"2026-07-13","balanceMinutes":0,"creditedMinutes":480,"workLogs":[]}""",
        )
        assertEquals(480, day.creditedMinutes)
        assertEquals(0, com.controlehoras.app.core.network.ApiJson.decodeFromString<HistoryDayDto>("""{"date":"2026-07-13"}""").creditedMinutes)
    }
}
