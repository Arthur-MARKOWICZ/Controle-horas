package com.controlehoras.app.navigation

import androidx.compose.runtime.Composable
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import com.controlehoras.app.auth.AuthFormState
import com.controlehoras.app.auth.LoginScreen
import com.controlehoras.app.auth.RegisterScreen

/** Graph shown while signed out: login and register. */
@Composable
fun AuthNavigation(
    form: AuthFormState,
    onLogin: (email: String, password: String) -> Unit,
    onRegister: (name: String, email: String, password: String) -> Unit,
    onClearError: () -> Unit,
    biometricEmail: String? = null,
    onBiometricLogin: (email: String) -> Unit = {},
) {
    val navController = rememberNavController()
    NavHost(navController = navController, startDestination = Routes.LOGIN) {
        composable(Routes.LOGIN) {
            LoginScreen(
                form = form,
                onLogin = onLogin,
                biometricEmail = biometricEmail,
                onBiometricLogin = onBiometricLogin,
                onNavigateToRegister = {
                    onClearError()
                    navController.navigate(Routes.REGISTER)
                },
            )
        }
        composable(Routes.REGISTER) {
            RegisterScreen(
                form = form,
                onRegister = onRegister,
                onNavigateBack = {
                    onClearError()
                    navController.popBackStack()
                },
            )
        }
    }
}
