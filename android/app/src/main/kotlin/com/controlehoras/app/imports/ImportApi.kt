package com.controlehoras.app.imports

import com.controlehoras.app.core.network.ApiEnvelope
import com.controlehoras.app.core.network.Authenticated
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.serialization.Serializable
import okhttp3.MultipartBody
import okhttp3.ResponseBody
import retrofit2.Retrofit
import retrofit2.http.GET
import retrofit2.http.Multipart
import retrofit2.http.POST
import retrofit2.http.Part
import retrofit2.http.Path
import retrofit2.http.Streaming
import javax.inject.Singleton

@Serializable
data class ImportErrorDto(val row: Int, val message: String)

@Serializable
data class ImportResultDto(
    val importedCount: Int = 0,
    val errorCount: Int = 0,
    val errors: List<ImportErrorDto> = emptyList(),
)

interface ImportApi {
    /** One file per request; the API rejects more than one part. */
    @Multipart
    @POST("api/migrations/import")
    suspend fun import(@Part file: MultipartBody.Part): ApiEnvelope<ImportResultDto>

    @Streaming
    @GET("api/migrations/template.{format}")
    suspend fun template(@Path("format") format: String): ResponseBody
}

@Module
@InstallIn(SingletonComponent::class)
object ImportApiModule {
    @Provides
    @Singleton
    fun importApi(@Authenticated retrofit: Retrofit): ImportApi = retrofit.create(ImportApi::class.java)
}
