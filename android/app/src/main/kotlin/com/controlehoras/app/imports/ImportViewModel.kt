package com.controlehoras.app.imports

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.controlehoras.app.core.network.ApiException
import com.controlehoras.app.core.network.ExportedFile
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class ImportUiState(
    val file: PickedFile? = null,
    val loading: Boolean = false,
    val result: ImportResultDto? = null,
    val error: String? = null,
    val pendingShare: ExportedFile? = null,
)

@HiltViewModel
class ImportViewModel @Inject constructor(private val repository: ImportRepository) : ViewModel() {
    private val _state = MutableStateFlow(ImportUiState())
    val state: StateFlow<ImportUiState> = _state.asStateFlow()

    fun onPicked(file: PickedFile) = _state.update { it.copy(file = file, result = null, error = null) }

    fun upload() {
        val file = _state.value.file
        if (file == null) {
            _state.update { it.copy(error = "Selecione um arquivo CSV ou XLSX.") }
            return
        }
        launchLoading {
            val result = repository.import(file)
            _state.update { it.copy(result = result) }
        }
    }

    fun download(format: TemplateFormat) = launchLoading {
        val exported = repository.template(format)
        _state.update { it.copy(pendingShare = exported) }
    }

    fun onShared() = _state.update { it.copy(pendingShare = null) }

    private fun launchLoading(action: suspend () -> Unit) {
        if (_state.value.loading) return
        viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null, result = null) }
            try {
                action()
            } catch (failure: ApiException) {
                _state.update { it.copy(error = failure.message) }
            }
            _state.update { it.copy(loading = false) }
        }
    }
}
