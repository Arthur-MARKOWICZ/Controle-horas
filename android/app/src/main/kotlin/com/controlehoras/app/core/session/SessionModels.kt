package com.controlehoras.app.core.session

import kotlinx.serialization.Serializable

@Serializable
enum class UserRole {
    ADMIN,
    MANAGER,
    USER,
    ;

    /** ADMIN and MANAGER see the management screens; the API still enforces the real permissions. */
    val canManageUsers: Boolean get() = this == ADMIN || this == MANAGER
    val isAdmin: Boolean get() = this == ADMIN
}

@Serializable
data class SessionUser(
    val userId: String,
    val name: String,
    val email: String,
    val role: UserRole,
)

/** Response of login, register and refresh on the `/api/auth/mobile` routes. */
@Serializable
data class AuthData(
    val token: String,
    val refreshToken: String? = null,
    val accessTokenExpiresAt: String? = null,
    val refreshTokenExpiresAt: String? = null,
    val userId: String,
    val name: String,
    val email: String,
    val role: UserRole,
) {
    fun toUser() = SessionUser(userId = userId, name = name, email = email, role = role)
}

sealed interface AuthState {
    data object Loading : AuthState
    data object Unauthenticated : AuthState
    data class Authenticated(val user: SessionUser) : AuthState
}
