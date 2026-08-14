package com.transitpulse.drivertracker.service

import com.transitpulse.drivertracker.data.ActiveTrip
import com.transitpulse.drivertracker.data.TrackingProblem
import com.transitpulse.drivertracker.data.TrackingRepository
import com.transitpulse.drivertracker.data.api.LocationReportDto
import com.transitpulse.drivertracker.data.api.TrackerApi
import retrofit2.HttpException
import java.io.IOException
import javax.inject.Inject

data class LocationFix(
    val latitude: Double,
    val longitude: Double,
    val bearing: Double?,
    val speed: Double?,
    val accuracy: Double?,
    val timeEpochSec: Long,
)

private const val CLOCK_SKEW_THRESHOLD = 3

/**
 * Sends one location fix per [report] call and derives [TrackingRepository]'s
 * problem state from the result. Plain class with no Android framework
 * dependency so it's directly unit-testable; the foreground service owns its
 * lifecycle and coroutine scope.
 */
class TripReporter @Inject constructor(
    private val api: TrackerApi,
    private val tracking: TrackingRepository,
) {
    private var gpsIsAvailable = true
    private var currentSendProblem = TrackingProblem.NONE
    private var consecutiveTimestampRejects = 0

    fun gpsAvailable(available: Boolean) {
        gpsIsAvailable = available
        refreshProblem()
    }

    suspend fun report(trip: ActiveTrip, fix: LocationFix) {
        val dto = LocationReportDto(
            vehicleId = trip.vehicleId,
            tripId = trip.locationTripId,
            latitude = fix.latitude,
            longitude = fix.longitude,
            bearing = fix.bearing?.takeIf { it in 0.0..360.0 },
            speed = fix.speed?.coerceAtLeast(0.0),
            accuracy = fix.accuracy,
            timestamp = fix.timeEpochSec,
        )
        try {
            api.postLocation(dto)
            consecutiveTimestampRejects = 0
            tracking.update { it.copy(fixesSent = it.fixesSent + 1) }
            currentSendProblem = TrackingProblem.NONE
            refreshProblem()
        } catch (e: HttpException) {
            when {
                e.code() == 401 -> {
                    currentSendProblem = TrackingProblem.AUTH_EXPIRED
                    refreshProblem()
                }
                e.code() == 429 -> Unit // rate-limited: drop silently, keep current status
                e.code() == 400 && isTimestampRejection(e) -> {
                    consecutiveTimestampRejects++
                    if (consecutiveTimestampRejects >= CLOCK_SKEW_THRESHOLD) {
                        currentSendProblem = TrackingProblem.CLOCK_SKEW
                        refreshProblem()
                    }
                }
                else -> Unit // other 4xx/5xx: drop and keep current status
            }
        } catch (e: IOException) {
            currentSendProblem = TrackingProblem.NO_NETWORK
            refreshProblem()
        }
    }

    private fun isTimestampRejection(e: HttpException): Boolean =
        e.response()?.errorBody()?.string()?.contains("timestamp") == true

    private fun refreshProblem() {
        val effective = if (!gpsIsAvailable) TrackingProblem.NO_GPS else currentSendProblem
        tracking.update { it.copy(problem = effective) }
    }
}
