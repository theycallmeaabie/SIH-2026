package com.transitpulse.drivertracker.data

import com.transitpulse.drivertracker.data.api.ApiFactory
import com.transitpulse.drivertracker.data.api.LoginRequest
import javax.inject.Inject

class AuthRepository @Inject constructor(
    private val sessionStore: SessionStore,
    private val apiFactory: ApiFactory,
    private val clock: () -> Long,
) {
    suspend fun login(serverUrl: String, email: String, password: String): Result<Unit> = try {
        val resp = apiFactory.create(serverUrl).login(LoginRequest(email, password))
        sessionStore.saveLogin(serverUrl, resp.token, clock())
        Result.success(Unit)
    } catch (e: Exception) {
        Result.failure(mapHttpError(e))
    }
}
