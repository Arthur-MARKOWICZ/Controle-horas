package com.controlehoras.app.core.network

import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.JsonElement
import retrofit2.HttpException
import java.io.IOException

/**
 * Runs a Retrofit call and maps every failure to [ApiException]. Error bodies are parsed from the
 * JSON envelope for any endpoint, including file downloads whose success body is binary.
 */
suspend fun <T> apiCall(block: suspend () -> T): T = try {
    block()
} catch (error: HttpException) {
    throw error.toApiException()
} catch (error: ApiException) {
    throw error
} catch (error: IOException) {
    throw ApiException(NETWORK_ERROR_MESSAGE, httpStatus = null, cause = error)
} catch (error: SerializationException) {
    throw ApiException("Unexpected server response", httpStatus = null, cause = error)
}

private fun HttpException.toApiException(): ApiException {
    val body = runCatching { response()?.errorBody()?.string() }.getOrNull()
    val message = body
        ?.let { runCatching { ApiJson.decodeFromString<ApiEnvelope<JsonElement>>(it).message }.getOrNull() }
        ?.takeIf { it.isNotBlank() }
        ?: "Request failed with status ${code()}"
    return ApiException(rawMessage = message, httpStatus = code(), cause = this)
}
