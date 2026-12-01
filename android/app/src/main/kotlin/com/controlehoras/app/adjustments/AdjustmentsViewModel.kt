package com.controlehoras.app.adjustments

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.controlehoras.app.core.format.currentMonthRange
import com.controlehoras.app.core.format.parseLocalInput
import com.controlehoras.app.core.format.toLocalInput
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.network.apiCall
import com.controlehoras.app.core.network.requireData
import com.controlehoras.app.history.HistoryDayDto
import com.controlehoras.app.users.ManagedUserDto
import com.controlehoras.app.users.UsersApi
import com.controlehoras.app.worklog.WorkLogDto
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.format.DateTimeParseException
import javax.inject.Inject

const val ADJUSTMENTS_PAGE_SIZE = 10
private const val INVALID_PERIOD = "O período deve ser válido, com a data inicial menor ou igual à data final."
private const val INVALID_TIMES = "Informe entrada e saída no formato AAAA-MM-DD HH:MM."

data class AdjustmentsUiState(
    val users: List<ManagedUserDto> = emptyList(),
    val userId: String? = null,
    val startDate: String = "",
    val endDate: String = "",
    val days: List<HistoryDayDto> = emptyList(),
    val total: Int = 0,
    val hourBankMinutes: Int? = null,
    val loading: Boolean = true,
    val saving: Boolean = false,
    /** Log being edited; null while creating. */
    val editing: WorkLogDto? = null,
    val entryText: String = "",
    val exitText: String = "",
    val error: String? = null,
    val message: String? = null,
) {
    val hasMore: Boolean get() = days.size < total
}

@HiltViewModel
class AdjustmentsViewModel @Inject constructor(
    private val api: AdjustmentsApi,
    private val usersApi: UsersApi,
) : ViewModel() {
    private val _state = MutableStateFlow(currentMonthRange().let { AdjustmentsUiState(startDate = it.first, endDate = it.second) })
    val state: StateFlow<AdjustmentsUiState> = _state.asStateFlow()

    // Range the loaded list belongs to; the date fields may be edited without being applied yet.
    private var applied: Pair<String, String> = _state.value.startDate to _state.value.endDate

    init {
        viewModelScope.launch {
            try {
                val users = apiCall { usersApi.list().requireData() }
                _state.update { it.copy(users = users, userId = users.firstOrNull()?.id) }
                fetch(offset = 0, append = false)
            } catch (failure: ApiException) {
                _state.update { it.copy(error = failure.message, loading = false) }
            }
        }
    }

    fun onStartDate(value: String) = _state.update { it.copy(startDate = value) }
    fun onEndDate(value: String) = _state.update { it.copy(endDate = value) }
    fun onEntryText(value: String) = _state.update { it.copy(entryText = value) }
    fun onExitText(value: String) = _state.update { it.copy(exitText = value) }

    fun selectUser(id: String) {
        _state.update { it.copy(userId = id, editing = null, entryText = "", exitText = "", message = null) }
        reload()
    }

    fun applyFilter() {
        val current = _state.value
        val valid = try {
            !LocalDate.parse(current.startDate).isAfter(LocalDate.parse(current.endDate))
        } catch (_: DateTimeParseException) {
            false
        }
        if (!valid) {
            _state.update { it.copy(error = INVALID_PERIOD) }
            return
        }
        applied = current.startDate to current.endDate
        reload()
    }

    fun loadMore() {
        val current = _state.value
        if (current.loading || !current.hasMore) return
        viewModelScope.launch { fetch(offset = current.days.size, append = true) }
    }

    fun startEdit(log: WorkLogDto) {
        val exit = log.exitAt ?: return // an open log is still being worked; it cannot be adjusted
        _state.update { it.copy(editing = log, entryText = toLocalInput(log.entryAt), exitText = toLocalInput(exit), message = null, error = null) }
    }

    fun cancelEdit() = _state.update { it.copy(editing = null, entryText = "", exitText = "") }

    fun save() {
        val current = _state.value
        val userId = current.userId ?: return
        if (current.saving) return
        val entry = parseLocalInput(current.entryText)
        val exit = parseLocalInput(current.exitText)
        if (entry == null || exit == null) {
            _state.update { it.copy(error = INVALID_TIMES, message = null) }
            return
        }
        val payload = WorkLogTimesPayload(entry, exit)
        val editing = current.editing
        work(if (editing != null) "Registro atualizado." else "Registro criado.") {
            if (editing != null) apiCall { api.update(userId, editing.id, payload) } else apiCall { api.create(userId, payload) }
            _state.update { it.copy(editing = null, entryText = "", exitText = "") }
        }
    }

    fun delete(log: WorkLogDto) {
        val userId = _state.value.userId ?: return
        if (log.exitAt == null || _state.value.saving) return
        work("Registro excluído e banco de horas recalculado.") {
            apiCall { api.delete(userId, log.id) }
            if (_state.value.editing?.id == log.id) _state.update { it.copy(editing = null, entryText = "", exitText = "") }
        }
    }

    fun recalculateWorkedDays() {
        val userId = _state.value.userId ?: return
        if (_state.value.saving) return
        viewModelScope.launch {
            _state.update { it.copy(saving = true, error = null, message = null) }
            try {
                val totals = apiCall { api.recalculateWorkedDays(userId).requireData() }
                fetch(offset = 0, append = false)
                _state.update {
                    it.copy(message = "Totais de dias atualizados: ${totals.total} (${totals.inSchedule} na jornada e ${totals.outsideSchedule} fora da jornada).")
                }
            } catch (failure: ApiException) {
                _state.update { it.copy(error = failure.message) }
            }
            _state.update { it.copy(saving = false) }
        }
    }

    /** Runs a mutation, then reloads the list from the first page and shows [success]. */
    private fun work(success: String, action: suspend () -> Unit) {
        viewModelScope.launch {
            _state.update { it.copy(saving = true, error = null, message = null) }
            try {
                action()
                fetch(offset = 0, append = false)
                _state.update { it.copy(message = success) }
            } catch (failure: ApiException) {
                _state.update { it.copy(error = failure.message) }
            }
            _state.update { it.copy(saving = false) }
        }
    }

    private fun reload() {
        viewModelScope.launch { fetch(offset = 0, append = false) }
    }

    private suspend fun fetch(offset: Int, append: Boolean) {
        val userId = _state.value.userId ?: run {
            _state.update { it.copy(loading = false) }
            return
        }
        _state.update { it.copy(loading = true, error = null) }
        try {
            val page = apiCall { api.history(userId, applied.first, applied.second, ADJUSTMENTS_PAGE_SIZE, offset).requireData() }
            _state.update {
                it.copy(
                    days = if (append) it.days + page.days else page.days,
                    total = page.pagination?.total ?: page.days.size,
                    hourBankMinutes = page.hourBankMinutes,
                )
            }
        } catch (failure: ApiException) {
            _state.update { it.copy(error = failure.message) }
        }
        _state.update { it.copy(loading = false) }
    }
}
