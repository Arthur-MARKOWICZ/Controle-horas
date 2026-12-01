package com.controlehoras.app.adjustments

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.controlehoras.app.core.format.formatDate
import com.controlehoras.app.core.format.formatSignedDuration
import com.controlehoras.app.core.format.formatTime
import com.controlehoras.app.users.UserPicker
import com.controlehoras.app.worklog.WorkLogDto

@Composable
fun AdjustmentsScreen(modifier: Modifier = Modifier, viewModel: AdjustmentsViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    AdjustmentsContent(state, viewModel, modifier)
}

@Composable
fun AdjustmentsContent(state: AdjustmentsUiState, actions: AdjustmentsViewModel, modifier: Modifier = Modifier) {
    var deleting by remember { mutableStateOf<WorkLogDto?>(null) }
    val logs = state.days.flatMap { day -> day.workLogs.map { day.date to it } }
    LazyColumn(modifier.fillMaxSize().padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Ajustes de ponto", style = MaterialTheme.typography.headlineSmall)
                Text("Crie ou corrija entrada e saída dos usuários.")
                Text("Usuário", style = MaterialTheme.typography.titleMedium)
                if (state.users.isEmpty() && !state.loading) Text("Nenhum usuário encontrado.")
                UserPicker(state.users, state.userId, actions::selectUser)
            }
        }
        item {
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("Período dos registros", style = MaterialTheme.typography.titleMedium)
                    OutlinedTextField(state.startDate, actions::onStartDate, Modifier.fillMaxWidth().testTag("adj-start"), label = { Text("Data inicial (AAAA-MM-DD)") }, singleLine = true)
                    OutlinedTextField(state.endDate, actions::onEndDate, Modifier.fillMaxWidth().testTag("adj-end"), label = { Text("Data final (AAAA-MM-DD)") }, singleLine = true)
                    OutlinedButton(actions::applyFilter, Modifier.fillMaxWidth().testTag("adj-filter"), enabled = !state.loading && !state.saving && state.userId != null) {
                        Text(if (state.loading) "Carregando..." else "Filtrar registros")
                    }
                    Text("Dias trabalhados", style = MaterialTheme.typography.titleMedium)
                    Text("Recalcula os totais absolutos dentro e fora da jornada.", style = MaterialTheme.typography.bodySmall)
                    OutlinedButton(actions::recalculateWorkedDays, Modifier.fillMaxWidth().testTag("adj-recalculate"), enabled = !state.loading && !state.saving && state.userId != null) {
                        Text(if (state.saving) "Aguarde..." else "Recalcular totais de dias")
                    }
                }
            }
        }
        item {
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(if (state.editing != null) "Editar registro" else "Novo registro", style = MaterialTheme.typography.titleMedium)
                    OutlinedTextField(state.entryText, actions::onEntryText, Modifier.fillMaxWidth().testTag("adj-entry"), label = { Text("Entrada (AAAA-MM-DD HH:MM)") }, placeholder = { Text("2026-07-13 08:00") }, singleLine = true)
                    OutlinedTextField(state.exitText, actions::onExitText, Modifier.fillMaxWidth().testTag("adj-exit"), label = { Text("Saída (AAAA-MM-DD HH:MM)") }, placeholder = { Text("2026-07-13 17:00") }, singleLine = true)
                    Text("Horários no fuso de São Paulo. Não são permitidos períodos sobrepostos.", style = MaterialTheme.typography.bodySmall)
                    Button(actions::save, Modifier.fillMaxWidth().testTag("adj-save"), enabled = !state.saving && state.userId != null) {
                        Text(if (state.saving) "Salvando..." else if (state.editing != null) "Salvar alteração" else "Criar registro")
                    }
                    if (state.editing != null) OutlinedButton(actions::cancelEdit, Modifier.fillMaxWidth()) { Text("Cancelar edição") }
                }
            }
        }
        item {
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag("adj-error")) }
                state.message?.let { Text(it, modifier = Modifier.testTag("adj-message")) }
                Text("Registros de ${runCatching { formatDate(state.startDate) }.getOrDefault(state.startDate)} a ${runCatching { formatDate(state.endDate) }.getOrDefault(state.endDate)}", style = MaterialTheme.typography.titleMedium)
                state.hourBankMinutes?.let { Text("Banco de horas atual: ${formatSignedDuration(it)}") }
                if (!state.loading && logs.isEmpty()) Text("Nenhum registro encontrado neste período.")
            }
        }
        items(logs, key = { (date, log) -> "$date-${log.id}" }) { (date, log) ->
            Row(Modifier.fillMaxWidth().testTag("adj-log-${log.id}"), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(formatDate(date), style = MaterialTheme.typography.titleSmall)
                    Text("${formatTime(log.entryAt)} – ${log.exitAt?.let(::formatTime) ?: "--:--"}")
                }
                OutlinedButton({ actions.startEdit(log) }, enabled = log.exitAt != null && !state.saving, modifier = Modifier.testTag("adj-edit-${log.id}")) { Text("Editar") }
                TextButton({ deleting = log }, enabled = log.exitAt != null && !state.saving, modifier = Modifier.testTag("adj-delete-${log.id}")) {
                    Text("Excluir", color = MaterialTheme.colorScheme.error)
                }
            }
        }
        if (state.hasMore) {
            item {
                OutlinedButton(actions::loadMore, Modifier.fillMaxWidth().testTag("adj-more"), enabled = !state.loading) {
                    Text(if (state.loading) "Carregando..." else "Carregar mais")
                }
            }
        }
    }
    deleting?.let { log ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text("Excluir registro") },
            text = { Text("Deseja excluir este registro de ponto? Esta ação não pode ser desfeita.") },
            confirmButton = { TextButton({ deleting = null; actions.delete(log) }, Modifier.testTag("adj-delete-confirm")) { Text("Excluir") } },
            dismissButton = { TextButton({ deleting = null }) { Text("Cancelar") } },
        )
    }
}
