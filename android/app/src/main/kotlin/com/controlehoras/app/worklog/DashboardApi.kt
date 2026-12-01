package com.controlehoras.app.worklog

import com.controlehoras.app.core.network.ApiEnvelope
import com.controlehoras.app.core.network.Authenticated
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
import retrofit2.Retrofit
import retrofit2.http.GET
import retrofit2.http.POST
import retrofit2.http.Path
import javax.inject.Singleton

@Serializable
data class WorkLogDto(
    val id: String,
    val entryAt: String,
    val exitAt: String? = null,
    val closeReason: String? = null,
)

@Serializable
data class HolidayDto(
    val name: String,
    val dayOff: Boolean = false,
    val kind: String = "HOLIDAY",
)

@Serializable
data class DashboardDto(
    val date: String,
    val workStartDate: String? = null,
    val dailyWorkloadMinutes: Int = 0,
    val standardEntryTime: String? = null,
    val standardExitTime: String? = null,
    val lunchEnabled: Boolean = true,
    val lunchDurationMinutes: Int = 60,
    val workDays: List<String> = emptyList(),
    val nextAction: String = "ENTRY",
    val expectedExitAt: String? = null,
    val workedMinutesToday: Int = 0,
    val pausedMinutesToday: Int = 0,
    val balanceMinutesToday: Int = 0,
    val hourBankMinutes: Int = 0,
    val workLogs: List<WorkLogDto> = emptyList(),
    val scheduleConfigured: Boolean = false,
    val holiday: HolidayDto? = null,
    val workedOnHoliday: Boolean = false,
)

/** `/api/dashboard/today` is also read by the schedule screen, which is why it lives here. */
interface DashboardApi {
    @GET("api/dashboard/today")
    suspend fun today(): ApiEnvelope<DashboardDto>

    @POST("api/work-logs/{action}")
    suspend fun register(@Path("action") action: String): ApiEnvelope<JsonElement>
}

@Module
@InstallIn(SingletonComponent::class)
object DashboardApiModule {
    @Provides
    @Singleton
    fun dashboardApi(@Authenticated retrofit: Retrofit): DashboardApi = retrofit.create(DashboardApi::class.java)
}
