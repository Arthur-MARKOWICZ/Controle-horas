package com.controlehoras.app.outsideschedule

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.network.apiCall
import com.controlehoras.app.core.network.requireData
import com.controlehoras.app.users.ManagedUserDto
import com.controlehoras.app.users.UsersApi
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

const val OUTSIDE_SCHEDULE_PAGE_SIZE = 10

data class OutsideScheduleUiState(
    val users: List<ManagedUserDto> = emptyList(),
    val userId: String? = null,
    val days: List<OutsideScheduleDayDto> = emptyList(),
    val total: Int = 0,
    val loading: Boolean = true,
    val error: String? = null,
) {
    val hasMore: Boolean get() = days.size < total
}

@HiltViewModel
class OutsideScheduleViewModel @Inject constructor(
    private val api: OutsideScheduleApi,
    private val usersApi: UsersApi,
) : ViewModel() {
    private val _state = MutableStateFlow(OutsideScheduleUiState())
    val state: StateFlow<OutsideScheduleUiState> = _state.asStateFlow()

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

    fun selectUser(id: String) {
        _state.update { it.copy(userId = id, days = emptyList(), total = 0) }
        viewModelScope.launch { fetch(offset = 0, append = false) }
    }

    fun loadMore() {
        val current = _state.value
        if (current.loading || !current.hasMore) return
        viewModelScope.launch { fetch(offset = current.days.size, append = true) }
    }

    private suspend fun fetch(offset: Int, append: Boolean) {
        val userId = _state.value.userId ?: run {
            _state.update { it.copy(loading = false) }
            return
        }
        _state.update { it.copy(loading = true, error = null) }
        try {
            val page = apiCall { api.days(userId, OUTSIDE_SCHEDULE_PAGE_SIZE, offset).requireData() }
            // Ignore a late answer for a user that is no longer selected.
            if (_state.value.userId == userId) {
                _state.update {
                    it.copy(
                        days = if (append) it.days + page.days else page.days,
                        total = page.pagination?.total ?: page.days.size,
                    )
                }
            }
        } catch (failure: ApiException) {
            _state.update { it.copy(error = failure.message) }
        }
        _state.update { it.copy(loading = false) }
    }
}
