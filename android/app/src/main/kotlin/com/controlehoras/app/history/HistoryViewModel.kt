package com.controlehoras.app.history

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.controlehoras.app.core.format.currentMonthRange
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.network.ExportedFile
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.format.DateTimeParseException
import javax.inject.Inject

data class HistoryUiState(
    val startDate: String,
    val endDate: String,
    val loading: Boolean = false,
    val exporting: Boolean = false,
    val summary: HistoryDto? = null,
    val days: List<HistoryDayDto> = emptyList(),
    val total: Int = 0,
    val error: String? = null,
    val pendingShare: ExportedFile? = null,
) {
    val hasMore: Boolean get() = days.size < total
}

private const val INVALID_PERIOD = "O período deve ser válido, com a data inicial menor ou igual à data final."

@HiltViewModel
class HistoryViewModel @Inject constructor(private val repository: HistoryRepository) : ViewModel() {
    private val _state = MutableStateFlow(currentMonthRange().let { HistoryUiState(it.first, it.second) })
    val state: StateFlow<HistoryUiState> = _state.asStateFlow()

    // Dates the loaded list belongs to; the text fields may be edited without being applied yet.
    private var applied: Pair<String, String>? = null

    init {
        applyFilter()
    }

    fun onStartDate(value: String) = _state.update { it.copy(startDate = value) }
    fun onEndDate(value: String) = _state.update { it.copy(endDate = value) }

    fun applyFilter() {
        val period = validPeriod() ?: return
        applied = period
        fetch(period, offset = 0, append = false)
    }

    fun loadMore() {
        val period = applied ?: return
        val current = _state.value
        if (current.loading || !current.hasMore) return
        fetch(period, offset = current.days.size, append = true)
    }

    fun export(format: ExportFormat) {
        val period = validPeriod() ?: return
        if (_state.value.exporting) return
        viewModelScope.launch {
            _state.update { it.copy(exporting = true, error = null) }
            try {
                val file = repository.export(format, period.first, period.second)
                _state.update { it.copy(pendingShare = file) }
            } catch (failure: ApiException) {
                _state.update { it.copy(error = failure.message) }
            }
            _state.update { it.copy(exporting = false) }
        }
    }

    fun onShared() = _state.update { it.copy(pendingShare = null) }

    private fun validPeriod(): Pair<String, String>? {
        val current = _state.value
        val valid = try {
            !LocalDate.parse(current.startDate).isAfter(LocalDate.parse(current.endDate))
        } catch (_: DateTimeParseException) {
            false
        }
        if (!valid) _state.update { it.copy(error = INVALID_PERIOD) }
        return if (valid) current.startDate to current.endDate else null
    }

    private fun fetch(period: Pair<String, String>, offset: Int, append: Boolean) {
        viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null) }
            try {
                val page = repository.page(period.first, period.second, offset)
                _state.update {
                    it.copy(
                        summary = page,
                        days = if (append) it.days + page.days else page.days,
                        total = page.pagination?.total ?: page.days.size,
                    )
                }
            } catch (failure: ApiException) {
                _state.update { it.copy(error = failure.message) }
            }
            _state.update { it.copy(loading = false) }
        }
    }
}
