package com.controlehoras.app.users

import com.controlehoras.app.core.network.ApiEnvelope
import com.controlehoras.app.core.network.Authenticated
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import retrofit2.Retrofit
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Path
import javax.inject.Singleton

/** A user as listed by `GET /api/users` (frontend `ManagedUser`). */
@Serializable
data class ManagedUserDto(
    val id: String,
    val name: String,
    val email: String,
    val role: String,
    val managerId: String? = null,
    val managerName: String? = null,
    val workStartDate: String? = null,
    val standardEntryTime: String? = null,
    val standardExitTime: String? = null,
    val lunchEnabled: Boolean = true,
    val lunchDurationMinutes: Int = 60,
    val workDays: List<String> = emptyList(),
    val deactivatedAt: String? = null,
) {
    val isDeactivated: Boolean get() = deactivatedAt != null
}

/** Body of `POST /api/users` and `PUT /api/users/{id}`; null fields are omitted from the JSON. */
@Serializable
data class ManagedUserPayload(
    val name: String,
    val email: String? = null,
    val password: String? = null,
    val role: String? = null,
    val managerId: String? = null,
    val standardEntryTime: String,
    val standardExitTime: String,
    val lunchEnabled: Boolean,
    val lunchDurationMinutes: Int,
    val workDays: List<String>,
    val workStartDate: String? = null,
)

interface UsersApi {
    @GET("api/users")
    suspend fun list(): ApiEnvelope<List<ManagedUserDto>>

    @POST("api/users")
    suspend fun create(@Body body: ManagedUserPayload): ApiEnvelope<ManagedUserDto>

    @PUT("api/users/{id}")
    suspend fun update(@Path("id") id: String, @Body body: ManagedUserPayload): ApiEnvelope<ManagedUserDto>

    /** The API requires the `managerId` key even to clear it, so the body is a raw object with an explicit null. */
    @PUT("api/users/{id}/manager")
    suspend fun assignManager(@Path("id") id: String, @Body body: JsonObject): ApiEnvelope<ManagedUserDto>

    @POST("api/users/{id}/deactivate")
    suspend fun deactivate(@Path("id") id: String): ApiEnvelope<ManagedUserDto>

    @POST("api/users/{id}/reactivate")
    suspend fun reactivate(@Path("id") id: String): ApiEnvelope<ManagedUserDto>
}

@Module
@InstallIn(SingletonComponent::class)
object UsersApiModule {
    @Provides
    @Singleton
    fun usersApi(@Authenticated retrofit: Retrofit): UsersApi = retrofit.create(UsersApi::class.java)
}
