package com.controlehoras.app.justifications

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
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.util.concurrent.CopyOnWriteArrayList

@OptIn(ExperimentalCoroutinesApi::class)
class JustificationsViewModelTest {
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

    private fun item(id: String, status: String = "PENDING", approved: String = "null") =
        """{"id":"$id","userId":"u1","userName":"Ana","date":"2026-07-13","text":"consulta","requestedMinutes":120,""" +
            """"approvedMinutes":$approved,"status":"$status","decisionNote":null}"""

    private fun respond(handler: (RecordedRequest) -> MockResponse) {
        fixture.server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                requests += request
                return handler(request)
            }
        }
    }

    private fun envelope(data: String) = jsonResponse(200, """{"success":true,"message":"ok","data":$data}""")

    private fun viewModel() = JustificationsViewModel(fixture.authedRetrofit.create(JustificationsApi::class.java))

    private suspend fun JustificationsViewModel.await(predicate: (JustificationsUiState) -> Boolean) =
        withTimeout(5_000) { state.first(predicate) }

    @Test
    fun `an employee loads only the own justifications`() = runBlocking {
        respond { envelope("[${item("a")}]") }
        val vm = viewModel()
        vm.load(canDecide = false)
        val loaded = vm.await { !it.loading && it.own.size == 1 }
        assertTrue(loaded.pending.isEmpty())
        assertTrue(requests.none { it.path == "/api/justifications/pending" })
    }

    @Test
    fun `a manager also loads the team queue`() = runBlocking {
        respond {
            if (it.path == "/api/justifications/pending") envelope("[${item("p")}]") else envelope("[${item("a")}]")
        }
        val vm = viewModel()
        vm.load(canDecide = true)
        val loaded = vm.await { !it.loading && it.pending.size == 1 }
        assertEquals("p", loaded.pending.single().id)
    }

    @Test
    fun `submit sends the request and refreshes the list`() = runBlocking {
        respond {
            when {
                it.method == "POST" -> envelope(item("new"))
                else -> envelope("[${item("new")}]")
            }
        }
        val vm = viewModel()
        vm.load(canDecide = false)
        vm.onDate("2026-07-13"); vm.onMinutes("120"); vm.onText("  consulta  ")
        vm.submit()
        val done = vm.await { it.message != null && !it.submitting }
        assertEquals("", done.text)
        val post = requests.first { it.method == "POST" }
        assertEquals("/api/users/me/justifications", post.path)
        assertEquals("""{"date":"2026-07-13","text":"consulta","requestedMinutes":120}""", post.body.readUtf8())
    }

    @Test
    fun `an invalid form sends nothing`() = runBlocking {
        respond { envelope("[]") }
        val vm = viewModel()
        vm.load(canDecide = false)
        vm.await { !it.loading }
        vm.onDate("13/07/2026"); vm.onMinutes("0"); vm.onText("")
        vm.submit()
        assertNotNull(vm.state.value.error)
        assertTrue(requests.none { it.method == "POST" })
    }

    @Test
    fun `approve sends the adjusted minutes and reject sends no note`() = runBlocking {
        respond { if (it.method == "POST") envelope(item("p", "APPROVED", "90")) else envelope("[]") }
        val vm = viewModel()
        vm.load(canDecide = true)
        vm.approve("p", "90")
        vm.await { it.message != null && !it.submitting }
        vm.reject("p")
        vm.await { !it.submitting }
        val posts = requests.filter { it.method == "POST" }
        assertEquals("/api/justifications/p/approve", posts[0].path)
        assertEquals("""{"approvedMinutes":90}""", posts[0].body.readUtf8())
        assertEquals("/api/justifications/p/reject", posts[1].path)
    }

    @Test
    fun `approve with invalid minutes is rejected locally`() = runBlocking {
        respond { envelope("[]") }
        val vm = viewModel()
        vm.load(canDecide = true)
        vm.await { !it.loading }
        vm.approve("p", "abc")
        assertNotNull(vm.state.value.error)
        assertTrue(requests.none { it.method == "POST" })
    }

    @Test
    fun `a server conflict becomes an error message`() = runBlocking {
        respond {
            if (it.method == "POST") jsonResponse(409, """{"success":false,"message":"There is already an active justification for this date","data":null}""")
            else envelope("[]")
        }
        val vm = viewModel()
        vm.load(canDecide = false)
        vm.onDate("2026-07-13"); vm.onMinutes("60"); vm.onText("x")
        vm.submit()
        val failed = vm.await { it.error != null && !it.submitting }
        assertEquals("There is already an active justification for this date", failed.error)
    }
}
