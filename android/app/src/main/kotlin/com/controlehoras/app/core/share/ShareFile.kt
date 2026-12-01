package com.controlehoras.app.core.share

import android.content.Context
import android.content.Intent
import androidx.core.content.FileProvider
import com.controlehoras.app.core.network.ExportedFile

/** Offers a file saved under the cache `exports/` folder to other apps through the system chooser. */
fun Context.shareFile(exported: ExportedFile, title: String) {
    val uri = FileProvider.getUriForFile(this, "$packageName.fileprovider", exported.file)
    val send = Intent(Intent.ACTION_SEND).apply {
        type = exported.mimeType
        putExtra(Intent.EXTRA_STREAM, uri)
        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
    }
    startActivity(Intent.createChooser(send, title))
}
