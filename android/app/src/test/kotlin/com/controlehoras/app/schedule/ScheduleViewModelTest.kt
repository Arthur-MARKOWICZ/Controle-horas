package com.controlehoras.app.schedule

import com.controlehoras.app.SessionFixture
import com.controlehoras.app.jsonResponse
import com.controlehoras.app.worklog.DashboardApi
import com.controlehoras.app.worklog.dashboardJson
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
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.util.concurrent.CopyOnWriteArrayList

@OptIn(ExperimentalCoroutinesApi::class)
class ScheduleViewModelTest {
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

    private fun viewModel() = ScheduleViewModel(
        fixture.authedRetrofit.create(DashboardApi::class.java),
        fixture.authedRetrofit.create(ScheduleApi::class.java),
    )

    private suspend fun ScheduleViewModel.await(predicate: (ScheduleUiState) -> Boolean) =
        withTimeout(5_000) { state.first(predicate) }

    @Test
    fun `saving sends the form and shows the workload recalculated by the API`() = runBlocking {
        var workload = 480
        respond {
            if (it.method == "PUT") {
                workload = 420 // the API, not the client, recomputes the daily workload
                jsonResponse(200, """{"success":true,"message":"ok","data":{}}""")
            } else {
                jsonResponse(200, dashboardJson(workload = workload))
            }
        }
        val vm = viewModel()
        val loaded = vm.await { it.dashboard != null && !it.loading }
        assertEquals(480, loaded.dashboard?.dailyWorkloadMinutes)
        assertEquals("08:30", loaded.entryTime)

        vm.onExitTime("16:30")
        vm.toggleDay("WEDNESDAY")
        vm.save()

        val saved = vm.await { it.message != null && !it.saving && !it.loading }
        assertEquals(420, saved.dashboard?.dailyWorkloadMinutes)
        val body = requests.first { it.method == "PUT" }.body.readUtf8()
        assertEquals("/api/users/me/daily-workload", requests.first { it.method == "PUT" }.path)
        assertTrue(body, """"standardExitTime":"16:30"""" in body)
        assertTrue(body, """"workDays":["MONDAY","TUESDAY","WEDNESDAY"]""" in body)
        assertTrue(body, "workStartDate" !in body)
    }

    @Test
    fun `invalid form is rejected without calling the API`() = runBlocking {
        respond { jsonResponse(200, dashboardJson()) }
        val vm = viewModel()
        vm.await { it.dashboard != null && !it.loading }

        vm.onEntryTime("8h30")
        vm.save()
        assertEquals("Informe a entrada no formato HH:MM.", vm.state.value.error)

        vm.onEntryTime("08:30")
        listOf("MONDAY", "TUESDAY").forEach(vm::toggleDay)
        vm.save()
        assertEquals("Selecione pelo menos um dia de trabalho.", vm.state.value.error)
        assertTrue(requests.none { it.method == "PUT" })
    }

    @Test
    fun `API refusal is shown and the form keeps the typed values`() = runBlocking {
        respond {
            if (it.method == "PUT") jsonResponse(400, """{"success":false,"message":"Invalid schedule","data":null}""")
            else jsonResponse(200, dashboardJson())
        }
        val vm = viewModel()
        vm.await { it.dashboard != null && !it.loading }
        vm.onExitTime("16:30")

        vm.save()

        val failed = vm.await { it.error != null && !it.saving }
        assertEquals("Invalid schedule", failed.error)
        assertEquals("16:30", failed.exitTime)
    }
}
