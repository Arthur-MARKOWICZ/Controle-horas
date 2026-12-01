package com.controlehoras.app.users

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
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.util.concurrent.CopyOnWriteArrayList

@OptIn(ExperimentalCoroutinesApi::class)
class UsersViewModelTest {
    @get:Rule
    val folder = TemporaryFolder()
    private lateinit var fixture: SessionFixture
    private val requests = CopyOnWriteArrayList<RecordedRequest>()
    private var users = listOf(user("u1", "Ana", "ADMIN"), user("u2", "Bia", "USER", managerId = "u1"))

    private fun user(id: String, name: String, role: String, managerId: String? = null, deactivated: Boolean = false) =
        """{"id":"$id","name":"$name","email":"$id@example.com","role":"$role","managerId":${managerId?.let { "\"$it\"" }},""" +
            """"managerName":null,"standardEntryTime":"08:30:00","standardExitTime":"17:20:00","lunchEnabled":true,""" +
            """"lunchDurationMinutes":60,"workDays":["MONDAY"],"deactivatedAt":${if (deactivated) "\"2026-01-01T00:00:00Z\"" else "null"}}"""

    private fun listJson() = """{"success":true,"message":"ok","data":[${users.joinToString(",")}]}"""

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

    private fun respond(handler: (RecordedRequest) -> MockResponse?) {
        fixture.server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                requests += request
                return handler(request)
                    ?: if (request.path == "/api/users" && request.method == "GET") jsonResponse(200, listJson()) else jsonResponse(200, """{"success":true,"message":"ok","data":null}""")
            }
        }
    }

    private suspend fun viewModel(role: UserRole): UsersViewModel {
        fixture.manager.start(AuthData("access", "refresh", userId = "u1", name = "Ana", email = "u1@example.com", role = role))
        return UsersViewModel(fixture.authedRetrofit.create(UsersApi::class.java), fixture.manager)
    }

    private suspend fun UsersViewModel.await(predicate: (UsersUiState) -> Boolean) = withTimeout(5_000) { state.first(predicate) }

    @Test
    fun `deactivating sends the request and lists the user as deactivated`() = runBlocking {
        respond {
            if (it.path == "/api/users/u2/deactivate") {
                users = listOf(users[0], user("u2", "Bia", "USER", deactivated = true))
                jsonResponse(200, """{"success":true,"message":"ok","data":null}""")
            } else null
        }
        val vm = viewModel(UserRole.ADMIN)
        val loaded = vm.await { it.users.size == 2 && !it.loading }
        assertTrue(loaded.canDeactivate(loaded.users[1]))
        assertFalse("never the own account", loaded.canDeactivate(loaded.users[0]))

        vm.deactivate(loaded.users[1])

        val after = vm.await { it.deactivatedUsers.size == 1 && !it.saving }
        assertEquals("POST", requests.last { it.path == "/api/users/u2/deactivate" }.method)
        assertEquals(listOf("u1"), after.activeUsers.map { it.id })
    }

    @Test
    fun `refused deactivation keeps the user active and shows the API reason`() = runBlocking {
        respond {
            if (it.path == "/api/users/u2/deactivate") {
                jsonResponse(409, """{"success":false,"message":"Reassign this user team before deactivating","data":null}""")
            } else null
        }
        val vm = viewModel(UserRole.ADMIN)
        val loaded = vm.await { it.users.size == 2 && !it.loading }

        vm.deactivate(loaded.users[1])

        val failed = vm.await { it.error != null && !it.saving }
        assertEquals("Reatribua a equipe deste usuário antes de desativá-lo.", failed.error)
        assertEquals(2, failed.activeUsers.size)
        assertTrue(failed.deactivatedUsers.isEmpty())
    }

    @Test
    fun `403 from the API is shown as final`() = runBlocking {
        respond {
            if (it.path == "/api/users/u2/deactivate") {
                jsonResponse(403, """{"success":false,"message":"Only administrators can deactivate users","data":null}""")
            } else null
        }
        val vm = viewModel(UserRole.ADMIN)
        val loaded = vm.await { it.users.size == 2 && !it.loading }

        vm.deactivate(loaded.users[1])

        assertEquals("Only administrators can deactivate users", vm.await { it.error != null && !it.saving }.error)
    }

    @Test
    fun `manager cannot deactivate or reactivate from the UI`() = runBlocking {
        respond { null }
        val vm = viewModel(UserRole.MANAGER)
        val loaded = vm.await { it.users.size == 2 && !it.loading }
        assertFalse(loaded.canDeactivate(loaded.users[1]))
        assertFalse(loaded.isAdmin)
    }

    @Test
    fun `create validates locally then posts role and manager chosen by the admin`() = runBlocking {
        respond { null }
        val vm = viewModel(UserRole.ADMIN)
        vm.await { !it.loading }
        vm.startCreate()
        vm.edit { it.copy(name = "Caio", email = "caio@example.com", password = "curta", role = "MANAGER") }

        vm.save()
        assertEquals("A senha deve ter no mínimo 8 caracteres.", vm.state.value.error)
        assertTrue(requests.none { it.method == "POST" })

        vm.edit { it.copy(password = "senha-longa") }
        vm.save()

        vm.await { it.form == null && it.message == "Usuário criado." }
        val body = requests.single { it.method == "POST" && it.path == "/api/users" }.body.readUtf8()
        assertTrue(body, body.contains(""""role":"MANAGER"""") && body.contains(""""managerId":"u1"""") && body.contains(""""email":"caio@example.com""""))
    }

    @Test
    fun `changing the manager of an edited user is a separate assignment with explicit null to clear`() = runBlocking {
        respond { null }
        val vm = viewModel(UserRole.ADMIN)
        val loaded = vm.await { it.users.size == 2 && !it.loading }
        vm.startEdit(loaded.users[1])
        vm.edit { it.copy(managerId = null) }

        vm.save()

        vm.await { it.form == null && it.message == "Usuário atualizado." }
        val update = requests.single { it.method == "PUT" && it.path == "/api/users/u2" }.body.readUtf8()
        assertFalse("email is not sent on update", update.contains("email"))
        assertEquals("""{"managerId":null}""", requests.single { it.path == "/api/users/u2/manager" }.body.readUtf8())
    }
}
