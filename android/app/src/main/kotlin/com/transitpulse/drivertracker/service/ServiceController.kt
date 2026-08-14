package com.transitpulse.drivertracker.service

/** Starts and stops the foreground location-tracking service. */
interface ServiceController {
    fun startTracking()
    fun stopTracking()
}
