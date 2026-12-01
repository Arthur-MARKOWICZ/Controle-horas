package com.controlehoras.app.outsideschedule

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
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.util.concurrent.CopyOnWriteArrayList

@OptIn(ExperimentalCoroutinesApi::class)
class OutsideScheduleViewModelTest {
    @get:Rule
    val folder = TemporaryFolder()

    private lateinit var fixture: SessionFixture
    private val requests = CopyOnWriteArrayList<RecordedRequest>()

    private val usersJson = """{"success":true,"message":"ok","data":[{"id":"u2","name":"Bia","email":"bia@example.com","role":"USER"}]}"""

    private fun days(vararg dates: String, total: Int, offset: Int) =
        """{"success":true,"message":"ok","data":{"days":[${dates.joinToString(",") { """{"date":"$it","workedMinutes":300,"workLogs":[{"id":"$it","entryAt":"${it}T12:00:00Z","exitAt":"${it}T17:00:00Z"}]}""" }}],""" +
            """"pagination":{"limit":10,"offset":$offset,"total":$total}}}"""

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
                return if (request.path == "/api/users") jsonResponse(200, usersJson) else handler(request)
            }
        }
    }

    private fun viewModel() = OutsideScheduleViewModel(
        fixture.authedRetrofit.create(OutsideScheduleApi::class.java),
        fixture.authedRetrofit.create(UsersApi::class.java),
    )

    private suspend fun OutsideScheduleViewModel.await(predicate: (OutsideScheduleUiState) -> Boolean) = withTimeout(5_000) { state.first(predicate) }

    @Test
    fun `pages append from the offset already shown`() = runBlocking {
        respond {
            if (it.requestUrl?.queryParameter("offset") == "0") days("2026-07-12", "2026-07-05", total = 3, offset = 0)
                .let { body -> jsonResponse(200, body) }
            else jsonResponse(200, days("2026-06-28", total = 3, offset = 2))
        }
        val vm = viewModel()
        assertTrue(vm.await { it.days.size == 2 && !it.loading }.hasMore)

        vm.loadMore()

        val all = vm.await { it.days.size == 3 && !it.loading }
        assertEquals(listOf("2026-07-12", "2026-07-05", "2026-06-28"), all.days.map { it.date })
        assertEquals("2", requests.last().requestUrl?.queryParameter("offset"))
        assertEquals("/api/users/u2/outside-schedule-work-days", requests.last().requestUrl?.encodedPath)
    }
}
