package com.controlehoras.app.worklog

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
import javax.inject.Inject

/** Actions of `POST /api/work-logs/{action}`; the value is the path segment. */
enum class WorkLogAction(val path: String) { ENTRY("entry"), EXIT("exit"), PAUSE("pause"), LUNCH("lunch"), RESUME("resume") }

data class TodayUiState(
    val loading: Boolean = true,
    val submitting: Boolean = false,
    val dashboard: DashboardDto? = null,
    val error: String? = null,
)

@HiltViewModel
class TodayViewModel @Inject constructor(private val api: DashboardApi) : ViewModel() {
    private val _state = MutableStateFlow(TodayUiState())
    val state: StateFlow<TodayUiState> = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        viewModelScope.launch { fetch() }
    }

    fun register(action: WorkLogAction) {
        if (_state.value.submitting) return
        viewModelScope.launch {
            _state.update { it.copy(submitting = true, error = null) }
            var error: String? = null
            try {
                apiCall { api.register(action.path) }
            } catch (failure: ApiException) {
                // 409 (open entry already exists): show the message, then reload so the actions match the server.
                error = failure.message
            }
            fetch(keepError = error)
            _state.update { it.copy(submitting = false) }
        }
    }

    private suspend fun fetch(keepError: String? = null) {
        _state.update { it.copy(loading = true, error = keepError) }
        try {
            val data = apiCall { api.today().requireData() }
            _state.update { it.copy(dashboard = data, loading = false) }
        } catch (failure: ApiException) {
            _state.update { it.copy(loading = false, error = keepError ?: failure.message) }
        }
    }
}
