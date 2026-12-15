package com.controlehoras.app.navigation

object Routes {
    const val LOGIN = "login"
    const val REGISTER = "register"

    // Bottom tabs
    const val TODAY = "today"
    const val HISTORY = "history"
    const val SCHEDULE = "schedule"
    const val MORE = "more"

    // Open to every role; the team queue inside is shown only to ADMIN/MANAGER
    const val JUSTIFICATIONS = "justifications"

    // Management screens, registered per role by managementEntries()
    const val USERS = "users"
    const val IMPORTS = "imports"
    const val ADJUSTMENTS = "adjustments"
    const val OUTSIDE_SCHEDULE = "outside-schedule"
}
