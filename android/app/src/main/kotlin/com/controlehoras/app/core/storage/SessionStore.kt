package com.controlehoras.app.core.storage

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import com.controlehoras.app.core.network.ApiJson
import com.controlehoras.app.core.session.SessionUser
import kotlinx.coroutines.flow.first
import java.security.GeneralSecurityException
import javax.inject.Inject
import javax.inject.Singleton

data class StoredSession(val refreshToken: String, val user: SessionUser)

/** Persists the refresh token and the user, both AES-GCM encrypted. The access token is never stored. */
@Singleton
class SessionStore @Inject constructor(
    private val dataStore: DataStore<Preferences>,
    private val cipher: AesGcmCipher,
) {
    suspend fun save(user: SessionUser, refreshToken: String?) {
        dataStore.edit { prefs ->
            prefs[USER_KEY] = cipher.encrypt(ApiJson.encodeToString(SessionUser.serializer(), user))
            if (refreshToken != null) prefs[REFRESH_TOKEN_KEY] = cipher.encrypt(refreshToken)
        }
    }

    /** Returns null when nothing is stored or the data can no longer be decrypted (then it is wiped). */
    suspend fun read(): StoredSession? {
        val prefs = dataStore.data.first()
        val encryptedToken = prefs[REFRESH_TOKEN_KEY] ?: return null
        val encryptedUser = prefs[USER_KEY] ?: return null
        return try {
            StoredSession(
                refreshToken = cipher.decrypt(encryptedToken),
                user = ApiJson.decodeFromString(SessionUser.serializer(), cipher.decrypt(encryptedUser)),
            )
        } catch (_: GeneralSecurityException) {
            clear()
            null
        } catch (_: IllegalArgumentException) {
            clear()
            null
        }
    }

    suspend fun clear() {
        dataStore.edit { it.clear() }
    }

    private companion object {
        val REFRESH_TOKEN_KEY = stringPreferencesKey("refresh_token")
        val USER_KEY = stringPreferencesKey("user")
    }
}
