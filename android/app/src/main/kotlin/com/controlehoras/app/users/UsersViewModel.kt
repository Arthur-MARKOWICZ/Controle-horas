package com.controlehoras.app.users

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.network.apiCall
import com.controlehoras.app.core.network.requireData
import com.controlehoras.app.core.session.AuthState
import com.controlehoras.app.core.session.SessionManager
import com.controlehoras.app.schedule.DEFAULT_WORK_DAYS
import com.controlehoras.app.schedule.TIME_PATTERN
import com.controlehoras.app.schedule.WEEK_DAYS
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import java.time.LocalDate
import java.time.format.DateTimeParseException
import javax.inject.Inject

private const val MIN_PASSWORD_LENGTH = 8

data class UserForm(
    /** Null while creating. */
    val id: String? = null,
    val name: String = "",
    val email: String = "",
    val password: String = "",
    val role: String = "USER",
    val managerId: String? = null,
    val entryTime: String = "08:30",
    val exitTime: String = "17:20",
    val lunchEnabled: Boolean = true,
    val lunchMinutes: String = "60",
    val workStartDate: String = "",
    val workDays: List<String> = DEFAULT_WORK_DAYS,
    /** Manager the user had when the form opened, to know whether a separate assignment is needed. */
    val originalManagerId: String? = null,
) {
    val isNew: Boolean get() = id == null
}

data class UsersUiState(
    val users: List<ManagedUserDto> = emptyList(),
    val loading: Boolean = true,
    val saving: Boolean = false,
    val form: UserForm? = null,
    val error: String? = null,
    val message: String? = null,
    val currentUserId: String? = null,
    val isAdmin: Boolean = false,
) {
    val activeUsers: List<ManagedUserDto> get() = users.filterNot { it.isDeactivated }
    val deactivatedUsers: List<ManagedUserDto> get() = users.filter { it.isDeactivated }
    val managers: List<ManagedUserDto> get() = activeUsers.filter { it.role == "ADMIN" || it.role == "MANAGER" }

    /** Only ADMIN deactivates, never the own account; the API still checks the creation tree and the team. */
    fun canDeactivate(user: ManagedUserDto) = isAdmin && user.id != currentUserId
}

@HiltViewModel
class UsersViewModel @Inject constructor(
    private val api: UsersApi,
    session: SessionManager,
) : ViewModel() {
    private val _state = MutableStateFlow(
        (session.state.value as? AuthState.Authenticated)?.user.let {
            UsersUiState(currentUserId = it?.userId, isAdmin = it?.role?.isAdmin == true)
        },
    )
    val state: StateFlow<UsersUiState> = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        viewModelScope.launch {
            _state.update { it.copy(loading = true) }
            try {
                val users = apiCall { api.list().requireData() }
                _state.update { it.copy(users = users) }
            } catch (failure: ApiException) {
                _state.update { it.copy(error = failure.message) }
            }
            _state.update { it.copy(loading = false) }
        }
    }

    fun startCreate() = _state.update {
        it.copy(form = UserForm(managerId = it.currentUserId), error = null, message = null)
    }

    fun startEdit(user: ManagedUserDto) = _state.update {
        it.copy(
            error = null,
            message = null,
            form = UserForm(
                id = user.id,
                name = user.name,
                email = user.email,
                role = user.role,
                managerId = user.managerId,
                originalManagerId = user.managerId,
                entryTime = user.standardEntryTime?.take(5) ?: "08:30",
                exitTime = user.standardExitTime?.take(5) ?: "17:20",
                lunchEnabled = user.lunchEnabled,
                lunchMinutes = user.lunchDurationMinutes.toString(),
                workStartDate = user.workStartDate.orEmpty(),
                workDays = user.workDays.ifEmpty { DEFAULT_WORK_DAYS },
            ),
        )
    }

    fun cancelForm() = _state.update { it.copy(form = null, error = null) }

    fun edit(change: (UserForm) -> UserForm) = _state.update { s -> s.copy(form = s.form?.let(change)) }

    fun toggleDay(day: String) = edit {
        it.copy(workDays = if (day in it.workDays) it.workDays - day else it.workDays + day)
    }

    fun save() {
        val current = _state.value
        val form = current.form ?: return
        if (current.saving) return
        val payload = validate(form, current.isAdmin) ?: return
        viewModelScope.launch {
            _state.update { it.copy(saving = true, error = null, message = null) }
            try {
                if (form.isNew) {
                    apiCall { api.create(payload) }
                } else {
                    apiCall { api.update(form.id!!, payload) }
                    if (current.isAdmin && form.role != "ADMIN" && form.managerId != form.originalManagerId) {
                        val body = JsonObject(mapOf("managerId" to (form.managerId?.let(::JsonPrimitive) ?: JsonNull)))
                        apiCall { api.assignManager(form.id!!, body) }
                    }
                }
                _state.update { it.copy(form = null, message = if (form.isNew) "Usuário criado." else "Usuário atualizado.") }
                load()
            } catch (failure: ApiException) {
                _state.update { it.copy(error = failure.message) }
            }
            _state.update { it.copy(saving = false) }
        }
    }

    fun deactivate(user: ManagedUserDto) = changeActive(user, active = false)
    fun reactivate(user: ManagedUserDto) = changeActive(user, active = true)

    private fun changeActive(user: ManagedUserDto, active: Boolean) {
        if (_state.value.saving) return
        viewModelScope.launch {
            _state.update { it.copy(saving = true, error = null, message = null) }
            try {
                apiCall { if (active) api.reactivate(user.id) else api.deactivate(user.id) }
                _state.update {
                    it.copy(message = if (active) "Usuário reativado." else "Usuário desativado. O histórico de ponto foi mantido.")
                }
                load()
            } catch (failure: ApiException) {
                // The API's reason (team to reassign, own account, tree) is shown as is; the list is unchanged.
                _state.update { it.copy(error = failure.message) }
            }
            _state.update { it.copy(saving = false) }
        }
    }

    private fun validate(form: UserForm, isAdmin: Boolean): ManagedUserPayload? {
        val error = when {
            form.name.isBlank() -> "Informe o nome."
            form.isNew && form.email.isBlank() -> "Informe o e-mail."
            form.isNew && form.password.length < MIN_PASSWORD_LENGTH -> "A senha deve ter no mínimo 8 caracteres."
            !TIME_PATTERN.matches(form.entryTime) -> "Informe a entrada no formato HH:MM."
            !TIME_PATTERN.matches(form.exitTime) -> "Informe a saída no formato HH:MM."
            form.lunchEnabled && form.lunchMinutes.toIntOrNull() == null -> "Informe a duração do almoço."
            form.workStartDate.isNotBlank() && !isCivilDate(form.workStartDate) -> "Informe a data de início como AAAA-MM-DD."
            form.workDays.isEmpty() -> "Selecione ao menos um dia de trabalho."
            else -> null
        }
        if (error != null) {
            _state.update { it.copy(error = error, message = null) }
            return null
        }
        return ManagedUserPayload(
            name = form.name.trim(),
            email = form.email.trim().takeIf { form.isNew },
            password = form.password.takeIf { form.isNew },
            role = if (isAdmin) form.role else "USER".takeIf { form.isNew },
            managerId = form.managerId.takeIf { form.isNew && isAdmin && form.role != "ADMIN" },
            standardEntryTime = form.entryTime,
            standardExitTime = form.exitTime,
            lunchEnabled = form.lunchEnabled,
            lunchDurationMinutes = form.lunchMinutes.toIntOrNull() ?: 60,
            workDays = WEEK_DAYS.filter { it in form.workDays },
            workStartDate = form.workStartDate.ifBlank { null },
        )
    }

    private fun isCivilDate(value: String) = try { LocalDate.parse(value); true } catch (_: DateTimeParseException) { false }
}
