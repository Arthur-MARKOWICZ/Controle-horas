package com.controlehoras.app.history

import com.controlehoras.app.core.network.ApiEnvelope
import com.controlehoras.app.core.network.Authenticated
import com.controlehoras.app.worklog.HolidayDto
import com.controlehoras.app.worklog.WorkLogDto
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.serialization.Serializable
import okhttp3.ResponseBody
import retrofit2.Retrofit
import retrofit2.http.GET
import retrofit2.http.Path
import retrofit2.http.Query
import retrofit2.http.Streaming
import javax.inject.Singleton

@Serializable
data class HistoryDayDto(
    val date: String,
    val workedMinutes: Int = 0,
    val pausedMinutes: Int = 0,
    val balanceMinutes: Int = 0,
    val creditedMinutes: Int = 0,
    val isComplete: Boolean = true,
    val workLogs: List<WorkLogDto> = emptyList(),
    val holiday: HolidayDto? = null,
    val workedOnHoliday: Boolean = false,
)

@Serializable
data class WorkedDayTotalsDto(val total: Int = 0, val inSchedule: Int = 0, val outsideSchedule: Int = 0)

@Serializable
data class PaginationDto(val limit: Int = 0, val offset: Int = 0, val total: Int = 0)

@Serializable
data class HistoryDto(
    val startDate: String,
    val endDate: String,
    val totalWorkedMinutes: Int = 0,
    val totalBalanceMinutes: Int = 0,
    val hourBankMinutes: Int = 0,
    val workedDayTotals: WorkedDayTotalsDto = WorkedDayTotalsDto(),
    val days: List<HistoryDayDto> = emptyList(),
    val pagination: PaginationDto? = null,
)

interface HistoryApi {
    @GET("api/history")
    suspend fun history(
        @Query("startDate") startDate: String,
        @Query("endDate") endDate: String,
        @Query("limit") limit: Int,
        @Query("offset") offset: Int,
    ): ApiEnvelope<HistoryDto>

    /** Binary on success; a non-2xx status carries the JSON envelope, which [apiCall] turns into a message. */
    @Streaming
    @GET("api/history/export.{format}")
    suspend fun export(
        @Path("format") format: String,
        @Query("startDate") startDate: String,
        @Query("endDate") endDate: String,
    ): ResponseBody
}

@Module
@InstallIn(SingletonComponent::class)
object HistoryApiModule {
    @Provides
    @Singleton
    fun historyApi(@Authenticated retrofit: Retrofit): HistoryApi = retrofit.create(HistoryApi::class.java)
}
