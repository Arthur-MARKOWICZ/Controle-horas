package com.controlehoras.app.core.network

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonElement
import okhttp3.ResponseBody
import java.io.File

class ExportedFile(val file: File, val mimeType: String)

/**
 * Writes a downloaded body to [target]. A 2xx response with a JSON body is the API's error envelope
 * (never a spreadsheet/PDF), so it is turned into an [ApiException] instead of being saved.
 */
suspend fun ResponseBody.saveTo(target: File, mimeType: String): ExportedFile = withContext(Dispatchers.IO) {
    use { body ->
        if (body.contentType()?.subtype == "json") {
            val envelope = ApiJson.decodeFromString<ApiEnvelope<JsonElement>>(body.string())
            throw ApiException(envelope.message.ifBlank { "Download failed" }, httpStatus = null)
        }
        target.parentFile?.mkdirs()
        body.byteStream().use { input -> target.outputStream().use { input.copyTo(it) } }
        ExportedFile(target, mimeType)
    }
}
