package com.controlehoras.app.schedule

import com.controlehoras.app.core.network.ApiEnvelope
import com.controlehoras.app.core.network.Authenticated
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
import retrofit2.Retrofit
import retrofit2.http.Body
import retrofit2.http.PUT
import javax.inject.Singleton

@Serializable
data class SchedulePayload(
    val standardEntryTime: String,
    val standardExitTime: String,
    val lunchEnabled: Boolean,
    val lunchDurationMinutes: Int,
    val workDays: List<String>,
    val workStartDate: String? = null,
)

interface ScheduleApi {
    @PUT("api/users/me/daily-workload")
    suspend fun update(@Body body: SchedulePayload): ApiEnvelope<JsonElement>
}

@Module
@InstallIn(SingletonComponent::class)
object ScheduleApiModule {
    @Provides
    @Singleton
    fun scheduleApi(@Authenticated retrofit: Retrofit): ScheduleApi = retrofit.create(ScheduleApi::class.java)
}
