package com.controlehoras.app.outsideschedule

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.controlehoras.app.core.format.formatDate
import com.controlehoras.app.core.format.formatTime
import com.controlehoras.app.core.format.formatWorkload
import com.controlehoras.app.users.UserPicker

@Composable
fun OutsideScheduleScreen(modifier: Modifier = Modifier, viewModel: OutsideScheduleViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    OutsideScheduleContent(state, viewModel::selectUser, viewModel::loadMore, modifier)
}

@Composable
fun OutsideScheduleContent(
    state: OutsideScheduleUiState,
    onSelectUser: (String) -> Unit,
    onLoadMore: () -> Unit,
    modifier: Modifier = Modifier,
) {
    LazyColumn(modifier.fillMaxSize().padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Dias fora da jornada", style = MaterialTheme.typography.headlineSmall)
                Text("Dias com trabalho registrado fora da jornada vigente naquela data.")
                Text("Usuário", style = MaterialTheme.typography.titleMedium)
                UserPicker(state.users, state.userId, onSelectUser)
                state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag("outside-error")) }
                if (state.loading) Text("Carregando...", modifier = Modifier.testTag("outside-loading"))
                else if (state.error == null && state.days.isEmpty()) {
                    Text("Nenhum dia fora da escala foi encontrado.", modifier = Modifier.testTag("outside-empty"))
                }
            }
        }
        items(state.days, key = { it.date }) { day ->
            Card(Modifier.fillMaxWidth().testTag("outside-day-${day.date}")) {
                Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween) {
                        Text(formatDate(day.date), style = MaterialTheme.typography.titleSmall)
                        Text(formatWorkload(day.workedMinutes))
                    }
                    day.workLogs.forEach { Text("${formatTime(it.entryAt)} – ${it.exitAt?.let(::formatTime) ?: "--:--"}") }
                }
            }
        }
        if (state.hasMore) {
            item {
                OutlinedButton(onLoadMore, Modifier.fillMaxWidth().testTag("outside-more"), enabled = !state.loading) {
                    Text(if (state.loading) "Carregando..." else "Carregar mais")
                }
            }
        }
    }
}
