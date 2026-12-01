package com.controlehoras.app.imports

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.controlehoras.app.core.share.shareFile
import kotlinx.coroutines.launch

// Providers report CSV as text/csv, text/plain or an Excel type depending on the app; the API checks the extension.
private val PICKER_TYPES = arrayOf(
    "text/csv", "text/comma-separated-values", "text/plain", "application/vnd.ms-excel",
    "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
)

@Composable
fun ImportScreen(modifier: Modifier = Modifier, viewModel: ImportViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) scope.launch { viewModel.onPicked(context.contentResolver.readPickedFile(uri)) }
    }
    LaunchedEffect(state.pendingShare) {
        val exported = state.pendingShare ?: return@LaunchedEffect
        viewModel.onShared()
        context.shareFile(exported, "Compartilhar modelo")
    }
    ImportContent(state, { picker.launch(PICKER_TYPES) }, viewModel::upload, viewModel::download, modifier)
}

@Composable
fun ImportContent(
    state: ImportUiState,
    onPick: () -> Unit,
    onUpload: () -> Unit,
    onDownload: (TemplateFormat) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text("Importação", style = MaterialTheme.typography.headlineSmall)
        Text("Planilha CSV ou XLSX, até 2 MB e 5.000 linhas.")
        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Enviar arquivo", style = MaterialTheme.typography.titleMedium)
                OutlinedButton(onPick, Modifier.fillMaxWidth().testTag("import-pick"), enabled = !state.loading) { Text("Escolher arquivo") }
                Text(state.file?.name ?: "Nenhum arquivo selecionado.", modifier = Modifier.testTag("import-file"))
                Button(onUpload, Modifier.fillMaxWidth().testTag("import-upload"), enabled = !state.loading && state.file != null) {
                    Text(if (state.loading) "Aguarde..." else "Importar")
                }
            }
        }
        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Arquivo modelo", style = MaterialTheme.typography.titleMedium)
                Text(
                    "Colunas: email, date, entry_at, exit_at, close_reason (PAUSE, LUNCH ou EXIT). " +
                        "Use data DD/MM/YYYY e horários HH:mm em 24 horas, como 13:00.",
                    style = MaterialTheme.typography.bodySmall,
                )
                OutlinedButton({ onDownload(TemplateFormat.CSV) }, Modifier.fillMaxWidth().testTag("import-template-csv"), enabled = !state.loading) { Text("Baixar modelo CSV") }
                OutlinedButton({ onDownload(TemplateFormat.XLSX) }, Modifier.fillMaxWidth().testTag("import-template-xlsx"), enabled = !state.loading) { Text("Baixar modelo XLSX") }
            }
        }
        state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag("import-error")) }
        state.result?.let { result ->
            Card(Modifier.fillMaxWidth().testTag("import-result")) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text("Resultado", style = MaterialTheme.typography.titleMedium)
                    Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween) { Text("Linhas importadas"); Text("${result.importedCount}") }
                    Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween) { Text("Linhas com erro"); Text("${result.errorCount}") }
                    result.errors.forEach {
                        Text("Linha ${it.row}: ${it.message}", color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
        }
    }
}
