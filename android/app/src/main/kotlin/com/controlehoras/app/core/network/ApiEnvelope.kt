package com.controlehoras.app.core.network

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/** Every public API response uses this envelope. */
@Serializable
data class ApiEnvelope<T>(
    val success: Boolean = false,
    val message: String = "",
    val data: T? = null,
)

val ApiJson = Json {
    ignoreUnknownKeys = true
    explicitNulls = false
}

/** Unwraps `data`, turning an unsuccessful envelope into a domain exception. */
fun <T> ApiEnvelope<T>.requireData(): T {
    if (success && data != null) return data
    throw ApiException(rawMessage = message.ifBlank { "Request failed" }, httpStatus = null)
}
