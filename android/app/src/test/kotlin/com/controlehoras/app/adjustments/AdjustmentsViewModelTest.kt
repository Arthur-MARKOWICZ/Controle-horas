package com.controlehoras.app.adjustments

import com.controlehoras.app.SessionFixture
import com.controlehoras.app.jsonResponse
import com.controlehoras.app.users.UsersApi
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
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.util.concurrent.CopyOnWriteArrayList

@OptIn(ExperimentalCoroutinesApi::class)
class AdjustmentsViewModelTest {
    @get:Rule
    val folder = TemporaryFolder()
    private lateinit var fixture: SessionFixture
    private val requests = CopyOnWriteArrayList<RecordedRequest>()

    private val usersJson = """{"success":true,"message":"ok","data":[{"id":"u2","name":"Bia","email":"bia@example.com","role":"USER"}]}"""
    private val historyJson = """{"success":true,"message":"ok","data":{"startDate":"2026-07-01","endDate":"2026-07-31","totalWorkedMinutes":480,""" +
        """"totalBalanceMinutes":0,"hourBankMinutes":-30,"workedDayTotals":{"total":1,"inSchedule":1,"outsideSchedule":0},"days":[""" +
        """{"date":"2026-07-13","workedMinutes":480,"balanceMinutes":0,"isComplete":true,"workLogs":[""" +
        """{"id":"l1","entryAt":"2026-07-13T11:00:00Z","exitAt":"2026-07-13T20:00:00Z"},{"id":"l2","entryAt":"2026-07-13T21:00:00Z"}]}],""" +
        """"pagination":{"limit":10,"offset":0,"total":1}}}"""

    @Before
    fun setUp() {
        Dispatchers.setMain(UnconfinedTestDispatcher())
        fixture = SessionFixture(folder.root).also { it.server.start() }
        fixture.server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                requests += request
                return when {
                    request.path == "/api/users" -> jsonResponse(200, usersJson)
                    request.path!!.startsWith("/api/users/u2/history") -> jsonResponse(200, historyJson)
                    request.path!!.endsWith("/worked-days/recalculate") ->
                        jsonResponse(200, """{"success":true,"message":"ok","data":{"total":9,"inSchedule":7,"outsideSchedule":2}}""")
                    else -> override?.invoke(request) ?: jsonResponse(200, """{"success":true,"message":"ok","data":null}""")
                }
            }
        }
    }

    private var override: ((RecordedRequest) -> MockResponse)? = null

    @After
    fun tearDown() {
        fixture.shutdown()
        Dispatchers.resetMain()
    }

    private fun viewModel() = AdjustmentsViewModel(
        fixture.authedRetrofit.create(AdjustmentsApi::class.java),
        fixture.authedRetrofit.create(UsersApi::class.java),
    )

    private suspend fun AdjustmentsViewModel.await(predicate: (AdjustmentsUiState) -> Boolean) = withTimeout(5_000) { state.first(predicate) }

    @Test
    fun `loads the first user history with the hour bank`() = runBlocking {
        val state = viewModel().await { it.days.isNotEmpty() && !it.loading }
        assertEquals("u2", state.userId)
        assertEquals(-30, state.hourBankMinutes)
        assertEquals("10", requests.last { it.path!!.contains("/history") }.requestUrl!!.queryParameter("limit"))
    }

    @Test
    fun `create sends São Paulo wall clock as UTC instants and reloads`() = runBlocking {
        val vm = viewModel()
        vm.await { it.days.isNotEmpty() && !it.loading }
        vm.onEntryText("2026-07-14 08:00")
        vm.onExitText("2026-07-14 17:00")
        val historiesBefore = requests.count { it.path!!.contains("/history") }

        vm.save()

        vm.await { it.message == "Registro criado." && !it.saving }
        val post = requests.single { it.method == "POST" && it.path == "/api/users/u2/work-logs" }
        assertEquals("""{"entryAt":"2026-07-14T11:00:00Z","exitAt":"2026-07-14T20:00:00Z"}""", post.body.readUtf8())
        assertEquals(historiesBefore + 1, requests.count { it.path!!.contains("/history") })
    }

    @Test
    fun `invalid times are rejected locally`() = runBlocking {
        val vm = viewModel()
        vm.await { it.days.isNotEmpty() && !it.loading }
        vm.onEntryText("14/07/2026 08:00")
        vm.onExitText("2026-07-14 17:00")

        vm.save()

        assertEquals("Informe entrada e saída no formato AAAA-MM-DD HH:MM.", vm.state.value.error)
        assertTrue(requests.none { it.method == "POST" })
    }

    @Test
    fun `edit loads the closed log into the form and saves with PUT`() = runBlocking {
        val vm = viewModel()
        val loaded = vm.await { it.days.isNotEmpty() && !it.loading }
        val closed = loaded.days.single().workLogs[0]
        val open = loaded.days.single().workLogs[1]

        vm.startEdit(open)
        assertNull("an open log cannot be edited", vm.state.value.editing)
        vm.startEdit(closed)
        assertEquals("2026-07-13 08:00", vm.state.value.entryText)
        vm.onExitText("2026-07-13 18:00")
        vm.save()

        vm.await { it.message == "Registro atualizado." && !it.saving }
        val put = requests.single { it.method == "PUT" }
        assertEquals("/api/users/u2/work-logs/l1", put.path)
        assertEquals("""{"entryAt":"2026-07-13T11:00:00Z","exitAt":"2026-07-13T21:00:00Z"}""", put.body.readUtf8())
        assertNull(vm.state.value.editing)
    }

    @Test
    fun `delete calls the API and the API refusal is shown`() = runBlocking {
        val vm = viewModel()
        val loaded = vm.await { it.days.isNotEmpty() && !it.loading }
        vm.delete(loaded.days.single().workLogs[0])
        vm.await { it.message == "Registro excluído e banco de horas recalculado." && !it.saving }
        assertEquals("DELETE", requests.last { it.path == "/api/users/u2/work-logs/l1" }.method)

        override = { jsonResponse(403, """{"success":false,"message":"Only administrators can adjust work logs","data":null}""") }
        vm.delete(loaded.days.single().workLogs[0])
        assertEquals("Only administrators can adjust work logs", vm.await { it.error != null && !it.saving }.error)
    }

    @Test
    fun `recalculate shows the totals returned by the API`() = runBlocking {
        val vm = viewModel()
        vm.await { it.days.isNotEmpty() && !it.loading }

        vm.recalculateWorkedDays()

        val done = vm.await { it.message != null && !it.saving }
        assertEquals("Totais de dias atualizados: 9 (7 na jornada e 2 fora da jornada).", done.message)
        assertEquals("POST", requests.last { it.path == "/api/users/u2/worked-days/recalculate" }.method)
    }
}
