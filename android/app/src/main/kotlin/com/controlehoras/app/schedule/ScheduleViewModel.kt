package com.controlehoras.app.schedule

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.network.apiCall
import com.controlehoras.app.core.network.requireData
import com.controlehoras.app.worklog.DashboardApi
import com.controlehoras.app.worklog.DashboardDto
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.format.DateTimeParseException
import javax.inject.Inject

val WEEK_DAYS = listOf("MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY")
val DEFAULT_WORK_DAYS = WEEK_DAYS.take(5)

internal val TIME_PATTERN = Regex("""([01]\d|2[0-3]):[0-5]\d""")

data class ScheduleUiState(
    val loading: Boolean = true,
    val saving: Boolean = false,
    /** Last dashboard from the API: the source of the (recalculated) daily workload shown to the user. */
    val dashboard: DashboardDto? = null,
    val entryTime: String = "",
    val exitTime: String = "",
    val lunchEnabled: Boolean = true,
    val lunchMinutes: String = "60",
    val workStartDate: String = "",
    val workDays: List<String> = DEFAULT_WORK_DAYS,
    val error: String? = null,
    val message: String? = null,
)

@HiltViewModel
class ScheduleViewModel @Inject constructor(
    private val dashboardApi: DashboardApi,
    private val scheduleApi: ScheduleApi,
) : ViewModel() {
    private val _state = MutableStateFlow(ScheduleUiState())
    val state: StateFlow<ScheduleUiState> = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        viewModelScope.launch { fetch() }
    }

    fun onEntryTime(value: String) = _state.update { it.copy(entryTime = value) }
    fun onExitTime(value: String) = _state.update { it.copy(exitTime = value) }
    fun onLunchEnabled(value: Boolean) = _state.update { it.copy(lunchEnabled = value) }
    fun onLunchMinutes(value: String) = _state.update { it.copy(lunchMinutes = value.filter(Char::isDigit)) }
    fun onWorkStartDate(value: String) = _state.update { it.copy(workStartDate = value) }
    fun toggleDay(day: String) = _state.update {
        it.copy(workDays = if (day in it.workDays) it.workDays - day else it.workDays + day)
    }

    fun save() {
        val current = _state.value
        if (current.saving) return
        val payload = validate(current) ?: return
        viewModelScope.launch {
            _state.update { it.copy(saving = true, error = null, message = null) }
            try {
                apiCall { scheduleApi.update(payload) }
                fetch(message = "Jornada atualizada com sucesso.")
            } catch (failure: ApiException) {
                _state.update { it.copy(error = failure.message) }
            }
            _state.update { it.copy(saving = false) }
        }
    }

    private fun validate(form: ScheduleUiState): SchedulePayload? {
        val error = when {
            !TIME_PATTERN.matches(form.entryTime) -> "Informe a entrada no formato HH:MM."
            !TIME_PATTERN.matches(form.exitTime) -> "Informe a saída no formato HH:MM."
            form.lunchEnabled && form.lunchMinutes.toIntOrNull() == null -> "Informe a duração do almoço."
            form.workStartDate.isNotBlank() && !isCivilDate(form.workStartDate) -> "Informe a data de início como AAAA-MM-DD."
            form.workDays.isEmpty() -> "Selecione pelo menos um dia de trabalho."
            else -> null
        }
        if (error != null) {
            _state.update { it.copy(error = error, message = null) }
            return null
        }
        return SchedulePayload(
            standardEntryTime = form.entryTime,
            standardExitTime = form.exitTime,
            lunchEnabled = form.lunchEnabled,
            lunchDurationMinutes = if (form.lunchEnabled) form.lunchMinutes.toInt() else form.dashboard?.lunchDurationMinutes ?: 60,
            workDays = WEEK_DAYS.filter { it in form.workDays },
            workStartDate = form.workStartDate.ifBlank { null },
        )
    }

    private fun isCivilDate(value: String) = try { LocalDate.parse(value); true } catch (_: DateTimeParseException) { false }

    private suspend fun fetch(message: String? = null) {
        _state.update { it.copy(loading = true) }
        try {
            val data = apiCall { dashboardApi.today().requireData() }
            _state.update {
                it.copy(
                    dashboard = data,
                    entryTime = data.standardEntryTime?.take(5).orEmpty(),
                    exitTime = data.standardExitTime?.take(5).orEmpty(),
                    lunchEnabled = data.lunchEnabled,
                    lunchMinutes = data.lunchDurationMinutes.toString(),
                    workStartDate = data.workStartDate.orEmpty(),
                    workDays = data.workDays.ifEmpty { DEFAULT_WORK_DAYS },
                    message = message,
                )
            }
        } catch (failure: ApiException) {
            _state.update { it.copy(error = failure.message) }
        }
        _state.update { it.copy(loading = false) }
    }
}
