package com.transitpulse.drivertracker.data

import com.transitpulse.drivertracker.data.api.EndTripRequest
import com.transitpulse.drivertracker.data.api.StartTripRequest
import com.transitpulse.drivertracker.data.api.TrackerApi
import javax.inject.Inject

class TripRepository @Inject constructor(
    private val api: TrackerApi,
    private val tripStateStore: TripStateStore,
    private val clock: () -> Long,
) {
    suspend fun start(vehicleId: String, routeId: String, serviceTripId: String): Result<ActiveTrip> = try {
        val trip = api.startTrip(StartTripRequest(vehicleId, routeId, serviceTripId))
        val active = ActiveTrip(
            tripDbId = trip.id,
            locationTripId = serviceTripId.ifBlank { routeId },
            vehicleId = vehicleId,
            routeId = routeId,
            startedAtEpochSec = clock(),
        )
        tripStateStore.saveActiveTrip(active)
        tripStateStore.addRecentRoute(routeId)
        Result.success(active)
    } catch (e: Exception) {
        Result.failure(mapHttpError(e))
    }

    suspend fun end(tripDbId: Long): Result<Unit> = try {
        api.endTrip(EndTripRequest(tripDbId))
        tripStateStore.clearActiveTrip()
        Result.success(Unit)
    } catch (e: Exception) {
        Result.failure(mapHttpError(e))
    }
}
