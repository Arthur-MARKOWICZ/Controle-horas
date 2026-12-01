package com.controlehoras.app.outsideschedule

import com.controlehoras.app.core.network.ApiEnvelope
import com.controlehoras.app.core.network.Authenticated
import com.controlehoras.app.history.PaginationDto
import com.controlehoras.app.worklog.WorkLogDto
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.serialization.Serializable
import retrofit2.Retrofit
import retrofit2.http.GET
import retrofit2.http.Path
import retrofit2.http.Query
import javax.inject.Singleton

@Serializable
data class OutsideScheduleDayDto(val date: String, val workedMinutes: Int = 0, val workLogs: List<WorkLogDto> = emptyList())

@Serializable
data class OutsideScheduleDto(val days: List<OutsideScheduleDayDto> = emptyList(), val pagination: PaginationDto? = null)

interface OutsideScheduleApi {
    @GET("api/users/{id}/outside-schedule-work-days")
    suspend fun days(@Path("id") userId: String, @Query("limit") limit: Int, @Query("offset") offset: Int): ApiEnvelope<OutsideScheduleDto>
}

@Module
@InstallIn(SingletonComponent::class)
object OutsideScheduleApiModule {
    @Provides
    @Singleton
    fun outsideScheduleApi(@Authenticated retrofit: Retrofit): OutsideScheduleApi = retrofit.create(OutsideScheduleApi::class.java)
}
