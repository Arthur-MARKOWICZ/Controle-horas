package com.controlehoras.app.schedule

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
import androidx.compose.material3.Checkbox
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.controlehoras.app.core.format.formatWorkload

// Sunday first, like the Brazilian calendar and the Expo WorkDaysField.
internal val DAY_NAMES = listOf(
    "SUNDAY" to "Domingo", "MONDAY" to "Segunda", "TUESDAY" to "Terça", "WEDNESDAY" to "Quarta",
    "THURSDAY" to "Quinta", "FRIDAY" to "Sexta", "SATURDAY" to "Sábado",
)

@Composable
fun ScheduleScreen(modifier: Modifier = Modifier, viewModel: ScheduleViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    LifecycleResumeEffect(Unit) {
        viewModel.load()
        onPauseOrDispose { }
    }
    ScheduleContent(state, viewModel, modifier)
}

@Composable
fun ScheduleContent(state: ScheduleUiState, actions: ScheduleViewModel, modifier: Modifier = Modifier) {
    Column(
        modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text("Jornada", style = MaterialTheme.typography.headlineSmall)
        Text("Horários, almoço e dias úteis.")
        state.dashboard?.let {
            Text("Carga diária: ${formatWorkload(it.dailyWorkloadMinutes)}", modifier = Modifier.testTag("schedule-workload"))
        }
        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Horário de trabalho", style = MaterialTheme.typography.titleMedium)
                OutlinedTextField(state.entryTime, actions::onEntryTime, Modifier.fillMaxWidth().testTag("schedule-entry"), label = { Text("Entrada padrão (HH:MM)") }, placeholder = { Text("08:30") }, singleLine = true)
                OutlinedTextField(state.exitTime, actions::onExitTime, Modifier.fillMaxWidth().testTag("schedule-exit"), label = { Text("Saída padrão (HH:MM)") }, placeholder = { Text("17:20") }, singleLine = true)
                Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween, Alignment.CenterVertically) {
                    Text("Usar horário de almoço")
                    Switch(state.lunchEnabled, actions::onLunchEnabled, Modifier.testTag("schedule-lunch-switch"))
                }
                if (state.lunchEnabled) {
                    OutlinedTextField(state.lunchMinutes, actions::onLunchMinutes, Modifier.fillMaxWidth().testTag("schedule-lunch"), label = { Text("Duração do almoço (minutos)") }, keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = KeyboardType.Number), singleLine = true)
                }
                OutlinedTextField(state.workStartDate, actions::onWorkStartDate, Modifier.fillMaxWidth().testTag("schedule-start"), label = { Text("Data de início (AAAA-MM-DD)") }, placeholder = { Text("2026-01-05") }, singleLine = true)
                Text("Dias de trabalho", style = MaterialTheme.typography.titleSmall)
                DAY_NAMES.forEach { (value, name) ->
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(value in state.workDays, { actions.toggleDay(value) }, Modifier.testTag("schedule-day-$value"))
                        Text(name)
                    }
                }
                Button(actions::save, Modifier.fillMaxWidth().testTag("schedule-save"), enabled = !state.saving) {
                    Text(if (state.saving) "Salvando..." else "Salvar jornada")
                }
            }
        }
        state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag("schedule-error")) }
        state.message?.let { Text(it, modifier = Modifier.testTag("schedule-message")) }
    }
}
