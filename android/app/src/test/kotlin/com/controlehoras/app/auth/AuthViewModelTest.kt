package com.controlehoras.app.auth

import com.controlehoras.app.SessionFixture
import com.controlehoras.app.authJson
import com.controlehoras.app.core.session.AuthData
import com.controlehoras.app.core.session.AuthState
import com.controlehoras.app.core.session.SessionUser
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
import okhttp3.mockwebserver.SocketPolicy
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.util.concurrent.CopyOnWriteArrayList

/** Characterization of the session behaviour of the Expo app (AuthContext.test.js, authService.js). */
@OptIn(ExperimentalCoroutinesApi::class)
class AuthViewModelTest {
    @get:Rule
    val folder = TemporaryFolder()
    private lateinit var fixture: SessionFixture
    private val requests = CopyOnWriteArrayList<RecordedRequest>()

    private val user = SessionUser("u1", "Ana", "ana@example.com", UserRole.USER)

    @Before
    fun setUp() {
        Dispatchers.setMain(UnconfinedTestDispatcher())
        fixture = SessionFixture(folder.root)
        fixture.server.start()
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

    private fun viewModel() = AuthViewModel(fixture.repository, fixture.biometric, fixture.manager)

    private suspend fun AuthViewModel.awaitState(predicate: (AuthState) -> Boolean) =
        withTimeout(5_000) { authState.first(predicate) }

    private suspend fun AuthViewModel.awaitIdle() = withTimeout(5_000) { form.first { !it.loading } }

    @Test
    fun `starts without a stored session and shows the login`() = runBlocking {
        respond { error("no request expected") }
        val vm = viewModel()
        assertEquals(AuthState.Unauthenticated, vm.awaitState { it != AuthState.Loading })
    }

    @Test
    fun `restore renews the access token from the stored refresh token`() = runBlocking {
        fixture.store.save(user, "stored-refresh")
        respond { jsonResponse(200, authJson("fresh", "rotated-refresh")) }
        val vm = viewModel()

        assertEquals(AuthState.Authenticated(user), vm.awaitState { it is AuthState.Authenticated })
        assertEquals("fresh", fixture.manager.accessToken)
        assertEquals("rotated-refresh", fixture.store.read()?.refreshToken)
        assertEquals("""{"refreshToken":"stored-refresh"}""", requests.single().body.readUtf8())
        assertEquals("/api/auth/mobile/refresh", requests.single().path)
    }

    @Test
    fun `restore with a rejected refresh clears the session`() = runBlocking {
        fixture.store.save(user, "stale")
        respond { jsonResponse(401, """{"success":false,"message":"Refresh token is invalid or expired"}""") }
        val vm = viewModel()

        vm.awaitState { it == AuthState.Unauthenticated }
        assertNull(fixture.store.read())
    }

    @Test
    fun `restore without network keeps the refresh token for the next start`() = runBlocking {
        fixture.store.save(user, "stored-refresh")
        respond { MockResponse().setSocketPolicy(SocketPolicy.DISCONNECT_AT_START) }
        val vm = viewModel()

        vm.awaitState { it == AuthState.Unauthenticated }
        assertEquals("stored-refresh", fixture.store.read()?.refreshToken)
    }

    @Test
    fun `valid login stores the session and authenticates`() = runBlocking {
        respond { if (it.path == "/api/auth/mobile/login") jsonResponse(200, authJson("access")) else error("unexpected ${it.path}") }
        val vm = viewModel()
        vm.awaitState { it == AuthState.Unauthenticated }

        vm.login(" ana@example.com ", "Senha123")

        assertEquals(AuthState.Authenticated(user), vm.awaitState { it is AuthState.Authenticated })
        assertEquals("""{"email":"ana@example.com","password":"Senha123"}""", requests.single().body.readUtf8())
        assertEquals("refresh-access", fixture.store.read()?.refreshToken)
    }

    @Test
    fun `invalid credentials keep the login and show the API message translated`() = runBlocking {
        respond { jsonResponse(401, """{"success":false,"message":"Invalid email or password","data":null}""") }
        val vm = viewModel()
        vm.awaitState { it == AuthState.Unauthenticated }

        vm.login("ana@example.com", "wrong")

        assertEquals("E-mail ou senha inválidos.", vm.awaitIdle().error)
        assertEquals(AuthState.Unauthenticated, vm.authState.value)
        assertNull(fixture.store.read())
    }

    @Test
    fun `register authenticates through the mobile route`() = runBlocking {
        respond { jsonResponse(201, authJson("access", role = "ADMIN")) }
        val vm = viewModel()
        vm.awaitState { it == AuthState.Unauthenticated }

        vm.register("Ana", "ana@example.com", "Senha123")

        val state = vm.awaitState { it is AuthState.Authenticated } as AuthState.Authenticated
        assertEquals(UserRole.ADMIN, state.user.role)
        assertEquals("/api/auth/mobile/register", requests.last().path)
    }

    @Test
    fun `logout revokes on the API and wipes local data`() = runBlocking {
        respond { jsonResponse(200, """{"success":true,"message":"Logout successful","data":null}""") }
        fixture.manager.start(AuthData("access", "refresh-1", userId = "u1", name = "Ana", email = "ana@example.com", role = UserRole.USER))
        val vm = viewModel()
        vm.awaitState { it is AuthState.Authenticated }
        requests.clear()

        vm.logout()

        vm.awaitState { it == AuthState.Unauthenticated }
        val logout = requests.single { it.path == "/api/auth/mobile/logout" }
        assertEquals("Bearer access", logout.getHeader("Authorization"))
        assertEquals("""{"refreshToken":"refresh-1"}""", logout.body.readUtf8())
        assertNull(fixture.store.read())
        assertNull(fixture.manager.accessToken)
    }

    @Test
    fun `logout without network still wipes local data`() = runBlocking {
        fixture.manager.start(AuthData("access", "refresh-1", userId = "u1", name = "Ana", email = "ana@example.com", role = UserRole.USER))
        fixture.server.shutdown()
        val vm = viewModel()

        vm.logout()

        vm.awaitState { it == AuthState.Unauthenticated }
        assertNull(fixture.store.read())
        assertNull(fixture.manager.accessToken)
        assertNotNull(vm)
    }

    @Test
    fun `password login offers activation when the device supports biometrics`() = runBlocking {
        respond { jsonResponse(200, authJson("access")) }
        val vm = viewModel()
        vm.awaitState { it == AuthState.Unauthenticated }

        vm.login("ana@example.com", "Senha123")

        vm.awaitState { it is AuthState.Authenticated }
        assertEquals(true, vm.biometricState.value.offerActivation)
    }

    @Test
    fun `password login does not offer activation without biometrics`() = runBlocking {
        fixture.vault.available = false
        respond { jsonResponse(200, authJson("access")) }
        val vm = viewModel()
        vm.awaitState { it == AuthState.Unauthenticated }

        vm.login("ana@example.com", "Senha123")

        vm.awaitState { it is AuthState.Authenticated }
        assertEquals(false, vm.biometricState.value.offerActivation)
        assertNull(vm.biometricState.value.loginEmail)
    }

    @Test
    fun `invalidated biometric login shows the message and stops offering the button`() = runBlocking {
        fixture.vault.metadata = com.controlehoras.app.core.biometric.BiometricMetadata("cred-1", "ana@example.com")
        fixture.vault.invalidated = true
        respond { error("no request expected") }
        val vm = viewModel()
        vm.awaitState { it == AuthState.Unauthenticated }
        assertEquals("ana@example.com", vm.biometricState.value.loginEmail)

        vm.loginWithBiometrics("ana@example.com")

        assertEquals("invalidated", vm.awaitIdle().error)
        assertNull(vm.biometricState.value.loginEmail)
    }

    @Test
    fun `logout revokes the biometric credential before the session`() = runBlocking {
        fixture.vault.metadata = com.controlehoras.app.core.biometric.BiometricMetadata("cred-1", "ana@example.com")
        respond { jsonResponse(200, """{"success":true,"message":"ok","data":null}""") }
        fixture.manager.start(AuthData("access", "refresh-1", userId = "u1", name = "Ana", email = "ana@example.com", role = UserRole.USER))
        val vm = viewModel()
        vm.awaitState { it is AuthState.Authenticated }
        requests.clear()

        vm.logout()

        vm.awaitState { it == AuthState.Unauthenticated }
        assertEquals(
            listOf("DELETE /api/auth/mobile/biometric-credentials/cred-1", "POST /api/auth/mobile/logout"),
            requests.map { "${it.method} ${it.path}" },
        )
        assertNull(fixture.vault.metadata)
    }
}
