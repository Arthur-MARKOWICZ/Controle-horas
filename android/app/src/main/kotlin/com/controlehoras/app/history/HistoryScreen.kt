package com.controlehoras.app.history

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
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.controlehoras.app.core.format.formatDate
import com.controlehoras.app.core.format.formatSignedDuration
import com.controlehoras.app.core.format.formatTime
import com.controlehoras.app.core.format.formatWorkload
import com.controlehoras.app.core.share.shareFile
import com.controlehoras.app.worklog.HolidayDto

private fun holidayLabel(holiday: HolidayDto) = when {
    holiday.kind == "BRIDGE" -> "Emenda"
    holiday.kind == "OBSERVED" -> "Folga transferida"
    holiday.dayOff -> "Feriado"
    else -> "Feriado trabalhado normalmente"
}

@Composable
fun HistoryScreen(modifier: Modifier = Modifier, viewModel: HistoryViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    LaunchedEffect(state.pendingShare) {
        val exported = state.pendingShare ?: return@LaunchedEffect
        viewModel.onShared()
        context.shareFile(exported, "Compartilhar histórico")
    }
    HistoryContent(
        state, viewModel::onStartDate, viewModel::onEndDate, viewModel::applyFilter,
        viewModel::loadMore, viewModel::export, modifier,
    )
}

@Composable
fun HistoryContent(
    state: HistoryUiState,
    onStartDate: (String) -> Unit,
    onEndDate: (String) -> Unit,
    onFilter: () -> Unit,
    onLoadMore: () -> Unit,
    onExport: (ExportFormat) -> Unit,
    modifier: Modifier = Modifier,
) {
    LazyColumn(
        modifier.fillMaxSize().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Histórico", style = MaterialTheme.typography.headlineSmall)
                Text("Consulte os dias trabalhados por período.")
                OutlinedTextField(state.startDate, onStartDate, Modifier.fillMaxWidth().testTag("history-start"), label = { Text("Data inicial (AAAA-MM-DD)") }, singleLine = true)
                OutlinedTextField(state.endDate, onEndDate, Modifier.fillMaxWidth().testTag("history-end"), label = { Text("Data final (AAAA-MM-DD)") }, singleLine = true)
                Button(onFilter, Modifier.fillMaxWidth().testTag("history-filter"), enabled = !state.loading && !state.exporting) {
                    Text(if (state.loading) "Carregando..." else "Filtrar")
                }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    val canExport = state.summary != null && !state.exporting
                    OutlinedButton({ onExport(ExportFormat.PDF) }, Modifier.weight(1f).testTag("export-pdf"), enabled = canExport) { Text("Exportar PDF") }
                    OutlinedButton({ onExport(ExportFormat.EXCEL) }, Modifier.weight(1f).testTag("export-excel"), enabled = canExport) { Text("Exportar Excel") }
                }
                state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag("history-error")) }
            }
        }
        state.summary?.let { summary ->
            item {
                Card(Modifier.fillMaxWidth()) {
                    Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text("Resumo do período", style = MaterialTheme.typography.titleMedium)
                        SummaryRow("Horas trabalhadas", formatWorkload(summary.totalWorkedMinutes))
                        SummaryRow("Saldo do período", formatSignedDuration(summary.totalBalanceMinutes))
                        SummaryRow("Banco acumulado", formatSignedDuration(summary.hourBankMinutes))
                        SummaryRow("Dias trabalhados", "${summary.workedDayTotals.total}")
                        Text("${summary.workedDayTotals.inSchedule} na jornada · ${summary.workedDayTotals.outsideSchedule} fora")
                    }
                }
            }
            item { Text("Dias do período", style = MaterialTheme.typography.titleMedium) }
            if (state.days.isEmpty()) item { Text("Nenhum registro encontrado.") }
        }
        items(state.days, key = { it.date }) { DayCard(it) }
        if (state.hasMore) {
            item {
                OutlinedButton(onLoadMore, Modifier.fillMaxWidth().testTag("history-more"), enabled = !state.loading) {
                    Text(if (state.loading) "Carregando..." else "Carregar mais")
                }
            }
        }
    }
}

@Composable
private fun SummaryRow(label: String, value: String) {
    Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween) { Text(label); Text(value, style = MaterialTheme.typography.titleSmall) }
}

/** One time-card day: Entry/Exit pairs, day-off reason or absence, total and balance as sent by the API. */
@Composable
private fun DayCard(day: HistoryDayDto) {
    val dayOff = day.workLogs.isEmpty() && day.holiday != null && (day.holiday.dayOff || day.balanceMinutes >= 0)
    Card(Modifier.fillMaxWidth().testTag("history-day-${day.date}")) {
        Row(Modifier.padding(12.dp), horizontalArrangement = Arrangement.SpaceBetween) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(formatDate(day.date), style = MaterialTheme.typography.titleSmall)
                if (day.holiday != null && !dayOff) Text(holidayLabel(day.holiday), style = MaterialTheme.typography.bodySmall)
                if (!day.isComplete) Text("Em andamento", style = MaterialTheme.typography.bodySmall)
                if (day.creditedMinutes > 0) Text("Abonado ${formatWorkload(day.creditedMinutes)}", style = MaterialTheme.typography.bodySmall)
                if (day.workedOnHoliday) Text("Trabalhou no feriado", style = MaterialTheme.typography.bodySmall)
                when {
                    day.workLogs.isNotEmpty() -> day.workLogs.forEach {
                        Text("${formatTime(it.entryAt)} – ${it.exitAt?.let(::formatTime) ?: "--:--"}")
                    }
                    dayOff -> Text(holidayLabel(day.holiday!!))
                    day.balanceMinutes < 0 -> Text("Falta", color = MaterialTheme.colorScheme.error)
                    else -> Text("Sem registro")
                }
            }
            Column(horizontalAlignment = androidx.compose.ui.Alignment.End) {
                Text(formatWorkload(day.workedMinutes))
                Text(formatSignedDuration(day.balanceMinutes), style = MaterialTheme.typography.bodySmall,
                    color = if (day.balanceMinutes < 0) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface)
            }
        }
    }
}
