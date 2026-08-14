package com.transitpulse.drivertracker.service

import android.content.Context
import android.content.Intent
import androidx.core.content.ContextCompat
import dagger.hilt.android.qualifiers.ApplicationContext
import javax.inject.Inject

class ServiceControllerImpl @Inject constructor(
    @ApplicationContext private val context: Context,
) : ServiceController {
    override fun startTracking() {
        ContextCompat.startForegroundService(context, Intent(context, LocationTrackingService::class.java))
    }

    override fun stopTracking() {
        context.stopService(Intent(context, LocationTrackingService::class.java))
    }
}
