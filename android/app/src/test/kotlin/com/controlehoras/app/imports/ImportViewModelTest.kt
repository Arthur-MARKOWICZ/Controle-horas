package com.controlehoras.app.imports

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
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.util.concurrent.CopyOnWriteArrayList

@OptIn(ExperimentalCoroutinesApi::class)
class ImportViewModelTest {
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

    private suspend fun viewModel(): ImportViewModel {
        fixture.manager.start(AuthData("access", "refresh", userId = "u1", name = "Ana", email = "a@example.com", role = UserRole.ADMIN))
        return ImportViewModel(ImportRepository(fixture.authedRetrofit.create(ImportApi::class.java), folder.newFolder("exports")))
    }

    private suspend fun ImportViewModel.await(predicate: (ImportUiState) -> Boolean) = withTimeout(5_000) { state.first(predicate) }

    private val csv = PickedFile("horas.csv", "email,date\n".toByteArray())

    @Test
    fun `upload sends one multipart file and shows the summary with row errors`() = runBlocking {
        respond {
            jsonResponse(
                200,
                """{"success":true,"message":"Import finished","data":{"importedCount":3,"errorCount":2,"errors":""" +
                    """[{"row":4,"message":"email is required"},{"row":7,"message":"close_reason must be PAUSE, LUNCH or EXIT"}]}}""",
            )
        }
        val vm = viewModel()
        vm.onPicked(csv)

        vm.upload()

        val done = vm.await { it.result != null && !it.loading }
        assertEquals(3, done.result?.importedCount)
        assertEquals(listOf(4, 7), done.result!!.errors.map { it.row })
        val request = requests.single()
        assertEquals("/api/migrations/import", request.path)
        assertEquals("Bearer access", request.getHeader("Authorization"))
        assertTrue(request.getHeader("Content-Type")!!.startsWith("multipart/form-data"))
        val body = request.body.readUtf8()
        assertTrue(body, body.contains("""name="file"; filename="horas.csv"""") && body.contains("email,date"))
        assertEquals(1, Regex("""Content-Disposition: form-data""").findAll(body).count())
    }

    @Test
    fun `file too large shows the API message translated and no result`() = runBlocking {
        respond { jsonResponse(413, """{"success":false,"message":"File exceeds maximum size of 2 MB","data":null}""") }
        val vm = viewModel()
        vm.onPicked(csv)

        vm.upload()

        val failed = vm.await { it.error != null && !it.loading }
        assertEquals("O arquivo excede o limite de 2 MB.", failed.error)
        assertNull(failed.result)
    }

    @Test
    fun `403 for a non admin is shown and nothing else happens`() = runBlocking {
        respond { jsonResponse(403, """{"success":false,"message":"Only administrators can import work logs","data":null}""") }
        val vm = viewModel()
        vm.onPicked(csv)

        vm.upload()

        assertEquals("Only administrators can import work logs", vm.await { it.error != null && !it.loading }.error)
    }

    @Test
    fun `upload without a file asks for one and sends nothing`() = runBlocking {
        val vm = viewModel()
        vm.upload()
        assertEquals("Selecione um arquivo CSV ou XLSX.", vm.state.value.error)
        assertTrue(requests.isEmpty())
    }

    @Test
    fun `template download is authenticated and offered to share`() = runBlocking {
        respond {
            MockResponse().setHeader("Content-Type", "text/csv").setBody(Buffer().writeUtf8("email,date,entry_at,exit_at,close_reason\n"))
        }
        val vm = viewModel()

        vm.download(TemplateFormat.CSV)

        val done = vm.await { it.pendingShare != null }
        assertEquals("work-logs-template.csv", done.pendingShare!!.file.name)
        assertTrue(done.pendingShare!!.file.readText().startsWith("email,date"))
        assertEquals("Bearer access", requests.single().getHeader("Authorization"))
        assertEquals("/api/migrations/template.csv", requests.single().path)
        vm.onShared()
        assertNull(vm.state.value.pendingShare)
    }

    @Test
    fun `template JSON error is a message not a file`() = runBlocking {
        respond { jsonResponse(403, """{"success":false,"message":"Only administrators can import work logs","data":null}""") }
        val vm = viewModel()

        vm.download(TemplateFormat.XLSX)

        val failed = vm.await { it.error != null && !it.loading }
        assertNull(failed.pendingShare)
    }
}
