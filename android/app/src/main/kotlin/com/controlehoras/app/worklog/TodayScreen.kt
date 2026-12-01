package com.controlehoras.app.worklog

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
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.compose.LifecycleResumeEffect
import com.controlehoras.app.core.format.formatDayTitle
import com.controlehoras.app.core.format.formatSignedDuration
import com.controlehoras.app.core.format.formatTime
import com.controlehoras.app.core.format.formatWorkload

private const val EMPTY_TIME = "--:--"

/** "Em jornada" / "Em almoço" / "Em pausa", or null when no session is open. Mirrors DashboardScreen.js. */
fun journeyState(data: DashboardDto): String? {
    if (!data.scheduleConfigured) return null
    return when (data.nextAction) {
        "PAUSE_OR_EXIT" -> "Em jornada"
        "RESUME" -> if (data.workLogs.lastOrNull()?.closeReason == "LUNCH") "Em almoço" else "Em pausa"
        else -> null
    }
}

fun holidayNotice(holiday: HolidayDto): String = when {
    holiday.kind == "BRIDGE" -> "— emenda de feriado: hoje não há carga de trabalho prevista."
    holiday.kind == "OBSERVED" -> "— folga transferida deste feriado: hoje não há carga de trabalho prevista."
    holiday.dayOff -> "— feriado: hoje não há carga de trabalho prevista."
    else -> "— feriado, mas a carga de trabalho de hoje continua valendo."
}

private fun statusLabel(log: WorkLogDto) = when {
    log.exitAt == null -> "Em andamento"
    log.closeReason == "LUNCH" -> "Almoço"
    log.closeReason == "PAUSE" -> "Pausa"
    else -> "Saída"
}

@Composable
fun TodayScreen(modifier: Modifier = Modifier, viewModel: TodayViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    // Reload when the tab comes back (the schedule may have changed), like useFocusEffect in the Expo app.
    LifecycleResumeEffect(Unit) {
        viewModel.load()
        onPauseOrDispose { }
    }
    TodayContent(state, viewModel::register, viewModel::load, modifier)
}

@Composable
fun TodayContent(
    state: TodayUiState,
    onAction: (WorkLogAction) -> Unit,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val data = state.dashboard
    if (data == null) {
        Column(modifier.fillMaxSize().padding(24.dp), Arrangement.spacedBy(12.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
            if (state.loading) CircularProgressIndicator() else {
                state.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                Button(onClick = onRetry) { Text("Tentar novamente") }
            }
        }
        return
    }
    val configured = data.scheduleConfigured
    val journey = journeyState(data)
    Column(
        modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(formatDayTitle(data.date), style = MaterialTheme.typography.headlineSmall)
        Text(
            if (configured) "${journey ?: "Sem jornada aberta"} · carga de ${formatWorkload(data.dailyWorkloadMinutes)}"
            else "Jornada não configurada",
            modifier = Modifier.testTag("journey-state"),
        )
        if (!configured) {
            Notice("Sua jornada de trabalho ainda não foi configurada. Defina horários, dias de trabalho e almoço na aba Jornada.")
        }
        data.holiday?.let { Notice("${it.name} ${holidayNotice(it)}", "holiday-notice") }

        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Metric("Saída prevista", if (configured && data.expectedExitAt != null) formatTime(data.expectedExitAt) else EMPTY_TIME)
                Metric("Horas hoje", configured.orDash { formatWorkload(data.workedMinutesToday) })
                Metric("Tempo em pausa", configured.orDash { formatWorkload(data.pausedMinutesToday) })
                Metric("Saldo do dia", configured.orDash { formatSignedDuration(data.balanceMinutesToday) })
                Metric("Banco de horas", configured.orDash { formatSignedDuration(data.hourBankMinutes) })
            }
        }

        // Only the actions the API says are valid next.
        if (configured) {
            val busy = state.submitting
            when (data.nextAction) {
                "ENTRY" -> ActionButton("Registrar entrada", busy, "action-entry") { onAction(WorkLogAction.ENTRY) }
                "PAUSE_OR_EXIT" -> {
                    ActionButton("Registrar saída", busy, "action-exit") { onAction(WorkLogAction.EXIT) }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton({ onAction(WorkLogAction.PAUSE) }, Modifier.weight(1f).testTag("action-pause"), enabled = !busy) { Text("Pausar") }
                        if (data.lunchEnabled) {
                            OutlinedButton({ onAction(WorkLogAction.LUNCH) }, Modifier.weight(1f).testTag("action-lunch"), enabled = !busy) { Text("Almoço") }
                        }
                    }
                }
                "RESUME" -> ActionButton("Retomar", busy, "action-resume") { onAction(WorkLogAction.RESUME) }
            }
        }
        state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag("today-error")) }

        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Registros de hoje", style = MaterialTheme.typography.titleMedium)
                if (data.workLogs.isEmpty()) Text("Nenhum horário registrado hoje.")
                data.workLogs.forEach { log ->
                    Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween) {
                        Text("${formatTime(log.entryAt)}  ${log.exitAt?.let(::formatTime) ?: EMPTY_TIME}")
                        Text(statusLabel(log), style = MaterialTheme.typography.labelLarge)
                    }
                }
            }
        }
    }
}

private inline fun Boolean.orDash(value: () -> String) = if (this) value() else EMPTY_TIME

@Composable
private fun Notice(text: String, tag: String = "notice") {
    Card(Modifier.fillMaxWidth().testTag(tag)) { Text(text, Modifier.padding(12.dp)) }
}

@Composable
private fun Metric(label: String, value: String) {
    Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween) {
        Text(label, style = MaterialTheme.typography.labelLarge)
        Text(value, style = MaterialTheme.typography.titleMedium)
    }
}

@Composable
private fun ActionButton(label: String, busy: Boolean, tag: String, onClick: () -> Unit) {
    Button(onClick, Modifier.fillMaxWidth().testTag(tag), enabled = !busy) { Text(if (busy) "Registrando..." else label) }
}
