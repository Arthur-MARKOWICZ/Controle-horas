package com.controlehoras.app.users

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp

/** Radio list used by the screens that act on "a user of my team". */
@Composable
fun UserPicker(users: List<ManagedUserDto>, selectedId: String?, onSelect: (String) -> Unit, modifier: Modifier = Modifier) {
    Column(modifier) {
        users.forEach { user ->
            Row(
                Modifier.fillMaxWidth().selectable(user.id == selectedId, onClick = { onSelect(user.id) }, role = Role.RadioButton)
                    .testTag("user-${user.id}"),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                RadioButton(user.id == selectedId, onClick = null)
                Column(Modifier.padding(start = 8.dp)) {
                    Text(user.name)
                    Text(user.email, style = androidx.compose.material3.MaterialTheme.typography.bodySmall)
                }
            }
        }
    }
}
