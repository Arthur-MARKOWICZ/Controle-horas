package com.controlehoras.app.adjustments

import com.controlehoras.app.core.network.ApiEnvelope
import com.controlehoras.app.core.network.Authenticated
import com.controlehoras.app.history.HistoryDto
import com.controlehoras.app.history.WorkedDayTotalsDto
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
import retrofit2.Retrofit
import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.GET
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Path
import retrofit2.http.Query
import javax.inject.Singleton

/** Entry and exit as UTC ISO-8601 instants. */
@Serializable
data class WorkLogTimesPayload(val entryAt: String, val exitAt: String)

interface AdjustmentsApi {
    @GET("api/users/{id}/history")
    suspend fun history(
        @Path("id") userId: String,
        @Query("startDate") startDate: String,
        @Query("endDate") endDate: String,
        @Query("limit") limit: Int,
        @Query("offset") offset: Int,
    ): ApiEnvelope<HistoryDto>

    @POST("api/users/{id}/work-logs")
    suspend fun create(@Path("id") userId: String, @Body body: WorkLogTimesPayload): ApiEnvelope<JsonElement>

    @PUT("api/users/{id}/work-logs/{logId}")
    suspend fun update(@Path("id") userId: String, @Path("logId") logId: String, @Body body: WorkLogTimesPayload): ApiEnvelope<JsonElement>

    @DELETE("api/users/{id}/work-logs/{logId}")
    suspend fun delete(@Path("id") userId: String, @Path("logId") logId: String): ApiEnvelope<JsonElement>

    @POST("api/users/{id}/worked-days/recalculate")
    suspend fun recalculateWorkedDays(@Path("id") userId: String): ApiEnvelope<WorkedDayTotalsDto>
}

@Module
@InstallIn(SingletonComponent::class)
object AdjustmentsApiModule {
    @Provides
    @Singleton
    fun adjustmentsApi(@Authenticated retrofit: Retrofit): AdjustmentsApi = retrofit.create(AdjustmentsApi::class.java)
}
