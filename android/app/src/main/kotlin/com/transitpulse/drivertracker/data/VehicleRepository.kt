package com.transitpulse.drivertracker.data

import com.transitpulse.drivertracker.data.api.TrackerApi
import com.transitpulse.drivertracker.data.api.VehicleDto
import javax.inject.Inject

class VehicleRepository @Inject constructor(private val api: TrackerApi) {
    suspend fun myVehicles(): Result<List<VehicleDto>> = try {
        Result.success(api.myVehicles())
    } catch (e: Exception) {
        Result.failure(mapHttpError(e))
    }
}
