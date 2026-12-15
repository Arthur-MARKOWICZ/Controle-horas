package com.controlehoras.app.justifications

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.network.apiCall
import com.controlehoras.app.core.network.requireData
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.format.DateTimeParseException
import javax.inject.Inject

private const val INVALID_FORM = "Informe uma data válida (AAAA-MM-DD), minutos maiores que zero e o motivo."
private const val INVALID_MINUTES = "Informe minutos maiores que zero."

data class JustificationsUiState(
    val own: List<JustificationDto> = emptyList(),
    val pending: List<JustificationDto> = emptyList(),
    val loading: Boolean = true,
    val submitting: Boolean = false,
    val date: String = "",
    val minutes: String = "",
    val text: String = "",
    val error: String? = null,
    val message: String? = null,
)

/** Own justifications for everyone; the team queue only for roles that can decide (the API stays the authority). */
@HiltViewModel
class JustificationsViewModel @Inject constructor(private val api: JustificationsApi) : ViewModel() {
    private val _state = MutableStateFlow(JustificationsUiState())
    val state: StateFlow<JustificationsUiState> = _state.asStateFlow()
    private var canDecide = false

    fun load(canDecide: Boolean) {
        this.canDecide = canDecide
        refresh()
    }

    fun onDate(value: String) = _state.update { it.copy(date = value) }
    fun onMinutes(value: String) = _state.update { it.copy(minutes = value) }
    fun onText(value: String) = _state.update { it.copy(text = value) }

    fun submit() {
        val current = _state.value
        val minutes = current.minutes.trim().toIntOrNull()
        val validDate = try {
            LocalDate.parse(current.date.trim())
            true
        } catch (_: DateTimeParseException) {
            false
        }
        if (!validDate || minutes == null || minutes < 1 || current.text.isBlank()) {
            _state.update { it.copy(error = INVALID_FORM, message = null) }
            return
        }
        run({ api.create(CreateJustificationPayload(current.date.trim(), current.text.trim(), minutes)).requireData() }) {
            it.copy(date = "", minutes = "", text = "")
        }
    }

    fun approve(id: String, minutesText: String) {
        val minutes = minutesText.trim().toIntOrNull()
        if (minutes == null || minutes < 1) {
            _state.update { it.copy(error = INVALID_MINUTES, message = null) }
            return
        }
        run({ api.approve(id, ApproveJustificationPayload(minutes)).requireData() })
    }

    fun reject(id: String) = run({ api.reject(id, RejectJustificationPayload()).requireData() })

    private fun <T> run(action: suspend () -> T, onSuccess: (JustificationsUiState) -> JustificationsUiState = { it }) {
        if (_state.value.submitting) return
        viewModelScope.launch {
            _state.update { it.copy(submitting = true, error = null, message = null) }
            try {
                apiCall { action() }
                _state.update { onSuccess(it).copy(message = "Salvo com sucesso.") }
                load()
            } catch (failure: ApiException) {
                _state.update { it.copy(error = failure.message) }
            }
            _state.update { it.copy(submitting = false) }
        }
    }

    private suspend fun load() {
        try {
            val own = apiCall { api.own().requireData() }
            val pending = if (canDecide) apiCall { api.pending().requireData() } else emptyList()
            _state.update { it.copy(own = own, pending = pending) }
        } catch (failure: ApiException) {
            _state.update { it.copy(error = failure.message) }
        }
    }

    private fun refresh() {
        viewModelScope.launch {
            _state.update { it.copy(loading = true) }
            load()
            _state.update { it.copy(loading = false) }
        }
    }
}
