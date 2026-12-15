package com.controlehoras.app.justifications

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.controlehoras.app.core.format.formatDate
import com.controlehoras.app.core.format.formatWorkload

private fun statusLabel(status: String) = when (status) {
    "APPROVED" -> "Aprovada"
    "REJECTED" -> "Rejeitada"
    else -> "Pendente"
}

@Composable
fun JustificationsScreen(canDecide: Boolean, modifier: Modifier = Modifier, viewModel: JustificationsViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    LaunchedEffect(canDecide) { viewModel.load(canDecide) }
    JustificationsContent(
        state, canDecide, viewModel::onDate, viewModel::onMinutes, viewModel::onText,
        viewModel::submit, viewModel::approve, viewModel::reject, modifier,
    )
}

@Composable
fun JustificationsContent(
    state: JustificationsUiState,
    canDecide: Boolean,
    onDate: (String) -> Unit,
    onMinutes: (String) -> Unit,
    onText: (String) -> Unit,
    onSubmit: () -> Unit,
    onApprove: (id: String, minutes: String) -> Unit,
    onReject: (id: String) -> Unit,
    modifier: Modifier = Modifier,
) {
    LazyColumn(modifier.fillMaxSize().padding(16.dp).testTag("justifications-list"), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Justificativas", style = MaterialTheme.typography.headlineSmall)
                Text("Peça o abono de minutos de um dia; o gestor aprova ou ajusta o valor.")
                OutlinedTextField(state.date, onDate, Modifier.fillMaxWidth().testTag("justification-date"), label = { Text("Data (AAAA-MM-DD)") }, singleLine = true)
                OutlinedTextField(state.minutes, onMinutes, Modifier.fillMaxWidth().testTag("justification-minutes"), label = { Text("Minutos a abonar") }, singleLine = true)
                OutlinedTextField(state.text, onText, Modifier.fillMaxWidth().testTag("justification-text"), label = { Text("Motivo") })
                Button(onSubmit, Modifier.fillMaxWidth().testTag("justification-submit"), enabled = !state.submitting) { Text("Enviar justificativa") }
                state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag("justification-error")) }
                state.message?.let { Text(it, modifier = Modifier.testTag("justification-message")) }
            }
        }
        if (canDecide) {
            item { Text("Pendentes da equipe", style = MaterialTheme.typography.titleMedium) }
            if (state.pending.isEmpty()) item { Text("Nenhuma justificativa pendente.") }
            items(state.pending, key = { "pending-${it.id}" }) { PendingCard(it, !state.submitting, onApprove, onReject) }
        }
        item { Text("Minhas justificativas", style = MaterialTheme.typography.titleMedium) }
        if (!state.loading && state.own.isEmpty()) item { Text("Você ainda não enviou justificativas.") }
        items(state.own, key = { "own-${it.id}" }) { OwnCard(it) }
    }
}

@Composable
private fun PendingCard(item: JustificationDto, enabled: Boolean, onApprove: (String, String) -> Unit, onReject: (String) -> Unit) {
    var minutes by remember(item.id) { mutableStateOf(item.requestedMinutes.toString()) }
    Card(Modifier.fillMaxWidth().testTag("pending-${item.id}")) {
        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("${item.userName} · ${formatDate(item.date)}", style = MaterialTheme.typography.titleSmall)
            Text(item.text)
            Text("Pedido: ${formatWorkload(item.requestedMinutes)}", style = MaterialTheme.typography.bodySmall)
            OutlinedTextField(minutes, { minutes = it }, Modifier.fillMaxWidth().testTag("approve-minutes-${item.id}"), label = { Text("Minutos a abonar") }, singleLine = true)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button({ onApprove(item.id, minutes) }, Modifier.weight(1f).testTag("approve-${item.id}"), enabled = enabled) { Text("Aprovar") }
                OutlinedButton({ onReject(item.id) }, Modifier.weight(1f).testTag("reject-${item.id}"), enabled = enabled) { Text("Rejeitar") }
            }
        }
    }
}

@Composable
private fun OwnCard(item: JustificationDto) {
    Card(Modifier.fillMaxWidth().testTag("own-${item.id}")) {
        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text("${formatDate(item.date)} · ${statusLabel(item.status)}", style = MaterialTheme.typography.titleSmall)
            Text(item.text)
            Text(
                "Pedido: ${formatWorkload(item.requestedMinutes)}" +
                    (item.approvedMinutes?.let { " · Abonado: ${formatWorkload(it)}" } ?: ""),
                style = MaterialTheme.typography.bodySmall,
            )
            item.decisionNote?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
        }
    }
}
