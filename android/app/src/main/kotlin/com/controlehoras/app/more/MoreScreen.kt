package com.controlehoras.app.more

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import com.controlehoras.app.core.session.SessionUser
import com.controlehoras.app.navigation.Routes
import com.controlehoras.app.navigation.managementEntries

/** Management entries come from [managementEntries]: each role sees only what the API lets it do. */
@Composable
fun MoreScreen(
    user: SessionUser,
    onNavigate: (route: String) -> Unit,
    onLogout: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier.fillMaxSize().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(user.name)
        Text(user.email)
        OutlinedButton(onClick = { onNavigate(Routes.JUSTIFICATIONS) }, modifier = Modifier.fillMaxWidth().testTag("more-${Routes.JUSTIFICATIONS}")) { Text("Justificativas") }
        managementEntries(user.role).forEach { (label, route) ->
            OutlinedButton(onClick = { onNavigate(route) }, modifier = Modifier.fillMaxWidth().testTag("more-$route")) { Text(label) }
        }
        Button(onClick = onLogout, modifier = Modifier.fillMaxWidth()) { Text("Sair") }
    }
}
