package com.controlehoras.app.worklog

import com.controlehoras.app.SessionFixture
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
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.util.concurrent.CopyOnWriteArrayList

@OptIn(ExperimentalCoroutinesApi::class)
class TodayViewModelTest {
    @get:Rule
    val folder = TemporaryFolder()
    private lateinit var fixture: SessionFixture
    private val requests = CopyOnWriteArrayList<RecordedRequest>()

    @Before
    fun setUp() {
        Dispatchers.setMain(UnconfinedTestDispatcher())
        fixture = SessionFixture(folder.root).also { it.server.start() }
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

    private fun viewModel() = TodayViewModel(fixture.authedRetrofit.create(DashboardApi::class.java))

    private suspend fun TodayViewModel.await(predicate: (TodayUiState) -> Boolean) =
        withTimeout(5_000) { state.first(predicate) }

    private val dashboardRequests get() = requests.count { it.path == "/api/dashboard/today" }

    @Test
    fun `loads the dashboard with API values`() = runBlocking {
        respond { jsonResponse(200, dashboardJson("PAUSE_OR_EXIT")) }
        val loaded = viewModel().await { it.dashboard != null && !it.loading }
        assertEquals("PAUSE_OR_EXIT", loaded.dashboard?.nextAction)
        assertEquals(480, loaded.dashboard?.dailyWorkloadMinutes)
    }

    @Test
    fun `registering posts the action then reloads the dashboard`() = runBlocking {
        var next = "ENTRY"
        respond {
            when (it.path) {
                "/api/work-logs/entry" -> { next = "PAUSE_OR_EXIT"; jsonResponse(201, """{"success":true,"message":"ok","data":{"id":"w1"}}""") }
                else -> jsonResponse(200, dashboardJson(next))
            }
        }
        val vm = viewModel()
        vm.await { it.dashboard?.nextAction == "ENTRY" && !it.loading }

        vm.register(WorkLogAction.ENTRY)

        val after = vm.await { it.dashboard?.nextAction == "PAUSE_OR_EXIT" && !it.submitting }
        assertNull(after.error)
        assertEquals("POST", requests.first { it.path == "/api/work-logs/entry" }.method)
    }

    @Test
    fun `409 shows the API message and reloads the dashboard`() = runBlocking {
        respond {
            if (it.path == "/api/work-logs/entry") {
                jsonResponse(409, """{"success":false,"message":"There is already an open work log","data":null}""")
            } else {
                jsonResponse(200, dashboardJson("PAUSE_OR_EXIT"))
            }
        }
        val vm = viewModel()
        vm.await { it.dashboard != null && !it.loading }
        val before = dashboardRequests

        vm.register(WorkLogAction.ENTRY)

        val after = vm.await { it.error != null && !it.submitting && !it.loading }
        assertEquals("There is already an open work log", after.error)
        assertEquals("PAUSE_OR_EXIT", after.dashboard?.nextAction)
        assertEquals(before + 1, dashboardRequests)
    }
}
