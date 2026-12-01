package com.controlehoras.app.core.network

import com.controlehoras.app.BuildConfig
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import retrofit2.Retrofit
import java.util.concurrent.TimeUnit
import javax.inject.Qualifier
import javax.inject.Singleton

/** Client with bearer token and 401 handling. Use it for every call except login/register/refresh. */
@Qualifier
@Retention(AnnotationRetention.BINARY)
annotation class Authenticated

/** Client without token or authenticator, used by the refresh flow itself. */
@Qualifier
@Retention(AnnotationRetention.BINARY)
annotation class Plain

private const val TIMEOUT_SECONDS = 15L

/** Retrofit needs a trailing slash on the base URL. */
fun String.asBaseUrl(): HttpUrl = (if (endsWith("/")) this else "$this/").toHttpUrl()

fun buildRetrofit(client: OkHttpClient, baseUrl: HttpUrl): Retrofit = Retrofit.Builder()
    .baseUrl(baseUrl)
    .client(client)
    .addConverterFactory(ApiJson.asConverterFactory("application/json".toMediaType()))
    .build()

@Module
@InstallIn(SingletonComponent::class)
object NetworkModule {
    @Provides
    @Singleton
    fun baseUrl(): HttpUrl = BuildConfig.API_BASE_URL.asBaseUrl()

    @Provides
    @Singleton
    @Plain
    fun plainClient(): OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(TIMEOUT_SECONDS, TimeUnit.SECONDS)
        .readTimeout(TIMEOUT_SECONDS, TimeUnit.SECONDS)
        .build()

    @Provides
    @Singleton
    @Authenticated
    fun authenticatedClient(
        @Plain plain: OkHttpClient,
        bearer: BearerInterceptor,
        authenticator: SessionAuthenticator,
    ): OkHttpClient = plain.newBuilder()
        .addInterceptor(bearer)
        .authenticator(authenticator)
        .build()

    @Provides
    @Singleton
    @Plain
    fun plainRetrofit(@Plain client: OkHttpClient, baseUrl: HttpUrl): Retrofit = buildRetrofit(client, baseUrl)

    @Provides
    @Singleton
    @Authenticated
    fun authenticatedRetrofit(@Authenticated client: OkHttpClient, baseUrl: HttpUrl): Retrofit =
        buildRetrofit(client, baseUrl)
}
