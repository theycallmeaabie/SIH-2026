package com.transitpulse.drivertracker.data

import com.transitpulse.drivertracker.data.api.RouteDto
import com.transitpulse.drivertracker.data.api.StopDto
import com.transitpulse.drivertracker.data.api.TrackerApi
import com.transitpulse.drivertracker.data.api.VehiclePositionDto
import javax.inject.Inject

class RouteRepository @Inject constructor(private val api: TrackerApi) {
    suspend fun routes(): Result<List<RouteDto>> = try {
        Result.success(api.routes())
    } catch (e: Exception) {
        Result.failure(mapHttpError(e))
    }

    suspend fun stops(routeId: String): Result<List<StopDto>> = try {
        Result.success(api.routeStops(routeId))
    } catch (e: Exception) {
        Result.failure(mapHttpError(e))
    }

    suspend fun vehiclePositions(): Result<List<VehiclePositionDto>> = try {
        Result.success(api.vehiclePositions())
    } catch (e: Exception) {
        Result.failure(mapHttpError(e))
    }
}
