package com.controlehoras.app.history

import android.content.Context
import com.controlehoras.app.core.network.ExportedFile
import com.controlehoras.app.core.network.apiCall
import com.controlehoras.app.core.network.requireData
import com.controlehoras.app.core.network.saveTo
import dagger.hilt.android.qualifiers.ApplicationContext
import java.io.File
import javax.inject.Inject

enum class ExportFormat(val path: String, val mimeType: String) {
    PDF("pdf", "application/pdf"),
    EXCEL("xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"),
}

/** [exportDir] is a folder under the app cache that `file_paths.xml` exposes through the FileProvider. */
class HistoryRepository(private val api: HistoryApi, private val exportDir: File) {
    @Inject
    constructor(api: HistoryApi, @ApplicationContext context: Context) : this(api, File(context.cacheDir, EXPORT_DIR))

    suspend fun page(startDate: String, endDate: String, offset: Int): HistoryDto =
        apiCall { api.history(startDate, endDate, PAGE_SIZE, offset).requireData() }

    suspend fun export(format: ExportFormat, startDate: String, endDate: String): ExportedFile = apiCall {
        api.export(format.path, startDate, endDate).saveTo(File(exportDir, "historico-horas.${format.path}"), format.mimeType)
    }

    companion object {
        const val PAGE_SIZE = 10
        const val EXPORT_DIR = "exports"
    }
}
