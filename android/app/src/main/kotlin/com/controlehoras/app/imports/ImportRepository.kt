package com.controlehoras.app.imports

import android.content.ContentResolver
import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import com.controlehoras.app.core.network.ExportedFile
import com.controlehoras.app.core.network.apiCall
import com.controlehoras.app.core.network.requireData
import com.controlehoras.app.core.network.saveTo
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.File
import javax.inject.Inject

/** The 2 MB limit of the API; one extra byte is read so an oversized file is still refused by the API. */
const val MAX_IMPORT_BYTES = 2 * 1024 * 1024

class PickedFile(val name: String, val bytes: ByteArray)

enum class TemplateFormat(val path: String, val mimeType: String) {
    CSV("csv", "text/csv"),
    XLSX("xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"),
}

/** [exportDir] is the cache folder exposed by `file_paths.xml`. */
class ImportRepository(private val api: ImportApi, private val exportDir: File) {
    @Inject
    constructor(api: ImportApi, @ApplicationContext context: Context) :
        this(api, File(context.cacheDir, "exports"))

    suspend fun import(file: PickedFile): ImportResultDto = apiCall {
        val type = if (file.name.endsWith(".xlsx", ignoreCase = true)) TemplateFormat.XLSX.mimeType else TemplateFormat.CSV.mimeType
        val part = MultipartBody.Part.createFormData("file", file.name, file.bytes.toRequestBody(type.toMediaType()))
        api.import(part).requireData()
    }

    suspend fun template(format: TemplateFormat): ExportedFile = apiCall {
        api.template(format.path).saveTo(File(exportDir, "work-logs-template.${format.path}"), format.mimeType)
    }
}

/** Reads the document chosen in the system picker, at most [MAX_IMPORT_BYTES] + 1 bytes. */
suspend fun ContentResolver.readPickedFile(uri: Uri): PickedFile = withContext(Dispatchers.IO) {
    val name = query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
        if (it.moveToFirst()) it.getString(0) else null
    } ?: uri.lastPathSegment ?: "arquivo"
    val bytes = openInputStream(uri)?.use { stream ->
        val buffer = ByteArray(MAX_IMPORT_BYTES + 1)
        var filled = 0
        while (filled < buffer.size) {
            val read = stream.read(buffer, filled, buffer.size - filled)
            if (read < 0) break
            filled += read
        }
        buffer.copyOf(filled)
    } ?: ByteArray(0)
    PickedFile(name, bytes)
}
