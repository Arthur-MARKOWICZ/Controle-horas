package com.controlehoras.app.justifications

import com.controlehoras.app.core.network.ApiEnvelope
import com.controlehoras.app.core.network.Authenticated
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.serialization.Serializable
import retrofit2.Retrofit
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.POST
import retrofit2.http.Path
import javax.inject.Singleton

@Serializable
data class JustificationDto(
    val id: String,
    val userId: String = "",
    val userName: String = "",
    val date: String,
    val text: String = "",
    val requestedMinutes: Int = 0,
    val approvedMinutes: Int? = null,
    val status: String = "PENDING",
    val decisionNote: String? = null,
)

@Serializable
data class CreateJustificationPayload(val date: String, val text: String, val requestedMinutes: Int)

@Serializable
data class ApproveJustificationPayload(val approvedMinutes: Int)

@Serializable
data class RejectJustificationPayload(val note: String? = null)

interface JustificationsApi {
    @POST("api/users/me/justifications")
    suspend fun create(@Body body: CreateJustificationPayload): ApiEnvelope<JustificationDto>

    @GET("api/users/me/justifications")
    suspend fun own(): ApiEnvelope<List<JustificationDto>>

    @GET("api/justifications/pending")
    suspend fun pending(): ApiEnvelope<List<JustificationDto>>

    @POST("api/justifications/{id}/approve")
    suspend fun approve(@Path("id") id: String, @Body body: ApproveJustificationPayload): ApiEnvelope<JustificationDto>

    @POST("api/justifications/{id}/reject")
    suspend fun reject(@Path("id") id: String, @Body body: RejectJustificationPayload): ApiEnvelope<JustificationDto>
}

@Module
@InstallIn(SingletonComponent::class)
object JustificationsApiModule {
    @Provides
    @Singleton
    fun justificationsApi(@Authenticated retrofit: Retrofit): JustificationsApi = retrofit.create(JustificationsApi::class.java)
}
