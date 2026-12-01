package com.controlehoras.app.navigation

import com.controlehoras.app.core.session.UserRole

data class ManagementEntry(val label: String, val route: String)

/**
 * Management screens a role can open, aligned with what the API allows (the API stays the authority
 * and its 403 is final):
 * - users: ADMIN and MANAGER (`requireManager`; deactivate/reactivate/role/manager are ADMIN-only inside the screen);
 * - import and templates: ADMIN only (`requireImportAdmin`);
 * - work log adjustments (create/edit/delete): ADMIN only (`requireAdminWorkLogAccess`);
 * - outside-schedule days: ADMIN and MANAGER (`requireHourBankAccess`).
 */
fun managementEntries(role: UserRole): List<ManagementEntry> = buildList {
    if (role.canManageUsers) add(ManagementEntry("Usuários", Routes.USERS))
    if (role.isAdmin) add(ManagementEntry("Importação", Routes.IMPORTS))
    if (role.isAdmin) add(ManagementEntry("Ajustes de ponto", Routes.ADJUSTMENTS))
    if (role.canManageUsers) add(ManagementEntry("Dias fora da jornada", Routes.OUTSIDE_SCHEDULE))
}
