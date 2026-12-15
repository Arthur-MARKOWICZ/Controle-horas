package com.controlehoras.app.navigation

import androidx.compose.foundation.layout.padding
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import com.controlehoras.app.adjustments.AdjustmentsScreen
import com.controlehoras.app.core.session.SessionUser
import com.controlehoras.app.history.HistoryScreen
import com.controlehoras.app.imports.ImportScreen
import com.controlehoras.app.justifications.JustificationsScreen
import com.controlehoras.app.more.MoreScreen
import com.controlehoras.app.outsideschedule.OutsideScheduleScreen
import com.controlehoras.app.schedule.ScheduleScreen
import com.controlehoras.app.users.UsersScreen
import com.controlehoras.app.worklog.TodayScreen

private data class Tab(val route: String, val label: String)

private val tabs = listOf(
    Tab(Routes.TODAY, "Hoje"),
    Tab(Routes.HISTORY, "Histórico"),
    Tab(Routes.SCHEDULE, "Jornada"),
    Tab(Routes.MORE, "Mais"),
)

/**
 * Signed-in graph. Management destinations are registered only for the roles in [managementEntries],
 * so a regular user cannot reach them even by route.
 */
@Composable
fun MainNavigation(user: SessionUser, onLogout: () -> Unit) {
    val navController = rememberNavController()
    val currentRoute = navController.currentBackStackEntryAsState().value?.destination?.route
    Scaffold(
        bottomBar = {
            NavigationBar {
                tabs.forEach { tab ->
                    NavigationBarItem(
                        selected = currentRoute == tab.route,
                        onClick = {
                            navController.navigate(tab.route) {
                                popUpTo(navController.graph.findStartDestination().id) { saveState = true }
                                launchSingleTop = true
                                restoreState = true
                            }
                        },
                        icon = { Text(tab.label.take(1)) },
                        label = { Text(tab.label) },
                    )
                }
            }
        },
    ) { padding ->
        val contentModifier = Modifier.padding(padding)
        NavHost(navController = navController, startDestination = Routes.TODAY) {
            composable(Routes.TODAY) { TodayScreen(contentModifier) }
            composable(Routes.HISTORY) { HistoryScreen(contentModifier) }
            composable(Routes.SCHEDULE) { ScheduleScreen(contentModifier) }
            composable(Routes.JUSTIFICATIONS) { JustificationsScreen(user.role.canManageUsers, contentModifier) }
            composable(Routes.MORE) {
                MoreScreen(
                    user = user,
                    onNavigate = { navController.navigate(it) },
                    onLogout = onLogout,
                    modifier = contentModifier,
                )
            }
            val allowed = managementEntries(user.role).map { it.route }
            if (Routes.USERS in allowed) composable(Routes.USERS) { UsersScreen(contentModifier) }
            if (Routes.IMPORTS in allowed) composable(Routes.IMPORTS) { ImportScreen(contentModifier) }
            if (Routes.ADJUSTMENTS in allowed) composable(Routes.ADJUSTMENTS) { AdjustmentsScreen(contentModifier) }
            if (Routes.OUTSIDE_SCHEDULE in allowed) composable(Routes.OUTSIDE_SCHEDULE) { OutsideScheduleScreen(contentModifier) }
        }
    }
}
