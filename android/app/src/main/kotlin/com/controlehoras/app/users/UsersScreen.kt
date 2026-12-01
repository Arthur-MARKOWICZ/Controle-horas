package com.controlehoras.app.users

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.Checkbox
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Switch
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
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.controlehoras.app.schedule.DAY_NAMES

private val ROLE_LABELS = mapOf("ADMIN" to "Admin", "MANAGER" to "Gestor", "USER" to "Colaborador")

@Composable
fun UsersScreen(modifier: Modifier = Modifier, viewModel: UsersViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    UsersContent(state, viewModel, modifier)
}

@Composable
fun UsersContent(state: UsersUiState, actions: UsersViewModel, modifier: Modifier = Modifier) {
    var confirming by remember { mutableStateOf<ManagedUserDto?>(null) }
    Column(
        modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text("Usuários", style = MaterialTheme.typography.headlineSmall)
        Text("Crie e organize as contas da sua equipe.")
        state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.testTag("users-error")) }
        state.message?.let { Text(it, modifier = Modifier.testTag("users-message")) }
        val form = state.form
        if (form == null) {
            Button(actions::startCreate, Modifier.fillMaxWidth().testTag("users-new")) { Text("Novo usuário") }
        } else {
            UserFormCard(form, state, actions)
        }
        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text("Equipe", style = MaterialTheme.typography.titleMedium)
                if (state.loading && state.users.isEmpty()) Text("Carregando...")
                else if (state.activeUsers.isEmpty()) Text("Nenhum usuário encontrado.")
                state.activeUsers.forEach { user ->
                    Row(Modifier.fillMaxWidth().testTag("user-row-${user.id}"), verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(user.name, style = MaterialTheme.typography.titleSmall)
                            Text(user.email, style = MaterialTheme.typography.bodySmall)
                            Text(ROLE_LABELS[user.role] ?: user.role, style = MaterialTheme.typography.bodySmall)
                            Text("Responsável: ${user.managerName ?: "Nenhum"}", style = MaterialTheme.typography.bodySmall)
                        }
                        Column(horizontalAlignment = Alignment.End) {
                            OutlinedButton({ actions.startEdit(user) }, enabled = !state.saving, modifier = Modifier.testTag("user-edit-${user.id}")) { Text("Editar") }
                            if (state.canDeactivate(user)) {
                                TextButton({ confirming = user }, enabled = !state.saving, modifier = Modifier.testTag("user-deactivate-${user.id}")) {
                                    Text("Desativar", color = MaterialTheme.colorScheme.error)
                                }
                            }
                        }
                    }
                }
            }
        }
        if (state.deactivatedUsers.isNotEmpty()) {
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text("Desativados", style = MaterialTheme.typography.titleMedium)
                    Text("Sem acesso ao sistema; o histórico de ponto continua guardado.", style = MaterialTheme.typography.bodySmall)
                    state.deactivatedUsers.forEach { user ->
                        Row(Modifier.fillMaxWidth().testTag("user-row-${user.id}"), verticalAlignment = Alignment.CenterVertically) {
                            Column(Modifier.weight(1f)) {
                                Text(user.name, style = MaterialTheme.typography.titleSmall)
                                Text(user.email, style = MaterialTheme.typography.bodySmall)
                                Text(ROLE_LABELS[user.role] ?: user.role, style = MaterialTheme.typography.bodySmall)
                            }
                            if (state.isAdmin) {
                                OutlinedButton({ actions.reactivate(user) }, enabled = !state.saving, modifier = Modifier.testTag("user-reactivate-${user.id}")) { Text("Reativar") }
                            }
                        }
                    }
                }
            }
        }
    }
    confirming?.let { user ->
        AlertDialog(
            onDismissRequest = { confirming = null },
            title = { Text("Desativar usuário") },
            text = { Text("Desativar ${user.name}? A pessoa perde o acesso ao sistema, mas o histórico de ponto é mantido e a conta pode ser reativada.") },
            confirmButton = {
                TextButton({ confirming = null; actions.deactivate(user) }, Modifier.testTag("user-deactivate-confirm")) { Text("Desativar") }
            },
            dismissButton = { TextButton({ confirming = null }) { Text("Cancelar") } },
        )
    }
}

@Composable
private fun UserFormCard(form: UserForm, state: UsersUiState, actions: UsersViewModel) {
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(if (form.isNew) "Criar usuário" else "Editar ${form.name}", style = MaterialTheme.typography.titleMedium)
            OutlinedTextField(form.name, { v -> actions.edit { it.copy(name = v) } }, Modifier.fillMaxWidth().testTag("user-name"), label = { Text("Nome") }, singleLine = true)
            if (form.isNew) {
                OutlinedTextField(form.email, { v -> actions.edit { it.copy(email = v) } }, Modifier.fillMaxWidth().testTag("user-email"), label = { Text("E-mail") }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email), singleLine = true)
                OutlinedTextField(form.password, { v -> actions.edit { it.copy(password = v) } }, Modifier.fillMaxWidth().testTag("user-password"), label = { Text("Senha") }, visualTransformation = PasswordVisualTransformation(), singleLine = true)
            }
            if (state.isAdmin) {
                Text("Papel", style = MaterialTheme.typography.titleSmall)
                ROLE_LABELS.forEach { (value, label) -> RadioRow(label, form.role == value, "user-role-$value") { actions.edit { it.copy(role = value) } } }
                if (form.role != "ADMIN") {
                    Text("Responsável", style = MaterialTheme.typography.titleSmall)
                    RadioRow("Nenhum", form.managerId == null, "user-manager-none") { actions.edit { it.copy(managerId = null) } }
                    state.managers.filter { it.id != form.id }.forEach { manager ->
                        RadioRow(manager.name, form.managerId == manager.id, "user-manager-${manager.id}") { actions.edit { it.copy(managerId = manager.id) } }
                    }
                }
            }
            OutlinedTextField(form.entryTime, { v -> actions.edit { it.copy(entryTime = v) } }, Modifier.fillMaxWidth().testTag("user-entry"), label = { Text("Entrada padrão (HH:MM)") }, singleLine = true)
            OutlinedTextField(form.exitTime, { v -> actions.edit { it.copy(exitTime = v) } }, Modifier.fillMaxWidth().testTag("user-exit"), label = { Text("Saída padrão (HH:MM)") }, singleLine = true)
            Row(Modifier.fillMaxWidth(), Arrangement.SpaceBetween, Alignment.CenterVertically) {
                Text("Usar horário de almoço")
                Switch(form.lunchEnabled, { v -> actions.edit { it.copy(lunchEnabled = v) } })
            }
            if (form.lunchEnabled) {
                OutlinedTextField(form.lunchMinutes, { v -> actions.edit { it.copy(lunchMinutes = v.filter(Char::isDigit)) } }, Modifier.fillMaxWidth().testTag("user-lunch"), label = { Text("Duração do almoço (minutos)") }, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), singleLine = true)
            }
            OutlinedTextField(form.workStartDate, { v -> actions.edit { it.copy(workStartDate = v) } }, Modifier.fillMaxWidth().testTag("user-start"), label = { Text("Data de início (AAAA-MM-DD)") }, singleLine = true)
            Text("Dias de trabalho", style = MaterialTheme.typography.titleSmall)
            DAY_NAMES.forEach { (value, name) ->
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Checkbox(value in form.workDays, { actions.toggleDay(value) })
                    Text(name)
                }
            }
            Button(actions::save, Modifier.fillMaxWidth().testTag("user-save"), enabled = !state.saving) {
                Text(if (state.saving) "Salvando..." else if (form.isNew) "Criar usuário" else "Salvar")
            }
            OutlinedButton(actions::cancelForm, Modifier.fillMaxWidth(), enabled = !state.saving) { Text("Cancelar") }
        }
    }
}

@Composable
private fun RadioRow(label: String, selected: Boolean, tag: String, onSelect: () -> Unit) {
    Row(Modifier.fillMaxWidth().selectable(selected, onClick = onSelect, role = Role.RadioButton).testTag(tag), verticalAlignment = Alignment.CenterVertically) {
        RadioButton(selected, onClick = null)
        Text(label, Modifier.padding(start = 8.dp))
    }
}
