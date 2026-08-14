package com.transitpulse.drivertracker.service

import android.app.NotificationManager
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.Network
import android.os.Build
import android.os.IBinder
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import com.google.android.gms.location.FusedLocationProviderClient
import com.google.android.gms.location.LocationAvailability
import com.google.android.gms.location.LocationCallback
import com.google.android.gms.location.LocationRequest
import com.google.android.gms.location.LocationResult
import com.google.android.gms.location.LocationServices
import com.google.android.gms.location.Priority
import com.transitpulse.drivertracker.data.ActiveTrip
import com.transitpulse.drivertracker.data.TrackingProblem
import com.transitpulse.drivertracker.data.TrackingRepository
import com.transitpulse.drivertracker.data.TrackingState
import com.transitpulse.drivertracker.data.TripStateStore
import dagger.hilt.android.AndroidEntryPoint
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import javax.inject.Inject

private const val LOCATION_INTERVAL_MS = 10_000L

/**
 * Foreground location-tracking shell. All send-loop and status-machine logic
 * lives in the plain, unit-tested [TripReporter] / [TrackingRepository]; this
 * class only wires Android framework callbacks (fused location, connectivity,
 * notification) to that core.
 */
@AndroidEntryPoint
class LocationTrackingService : Service() {

    @Inject lateinit var tripReporter: TripReporter
    @Inject lateinit var tripStateStore: TripStateStore
    @Inject lateinit var trackingRepository: TrackingRepository

    private val serviceScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private lateinit var fusedLocationClient: FusedLocationProviderClient
    private var locationCallback: LocationCallback? = null
    private var connectivityManager: ConnectivityManager? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        fusedLocationClient = LocationServices.getFusedLocationProviderClient(this)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        postForegroundNotification()

        val trip = runBlocking { tripStateStore.activeTrip.first() }
        if (trip == null) {
            stopSelf()
            return START_STICKY
        }

        trackingRepository.update { it.copy(active = true, tripStartedAtEpochSec = trip.startedAtEpochSec) }
        startLocationUpdates(trip)
        registerNetworkCallback()

        trackingRepository.state
            .onEach { state -> refreshNotification(state.problem) }
            .launchIn(serviceScope)

        return START_STICKY
    }

    private fun postForegroundNotification() {
        val notification = TrackingNotification.buildActive(this)
        if (Build.VERSION.SDK_INT >= 34) {
            ServiceCompat.startForeground(
                this, TRACKING_NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_LOCATION,
            )
        } else {
            startForeground(TRACKING_NOTIFICATION_ID, notification)
        }
    }

    private fun startLocationUpdates(trip: ActiveTrip) {
        val hasFineLocation = ContextCompat.checkSelfPermission(
            this, android.Manifest.permission.ACCESS_FINE_LOCATION,
        ) == android.content.pm.PackageManager.PERMISSION_GRANTED
        if (!hasFineLocation) {
            showPausedNotification()
            return
        }

        val request = LocationRequest.Builder(Priority.PRIORITY_HIGH_ACCURACY, LOCATION_INTERVAL_MS).build()
        val callback = object : LocationCallback() {
            override fun onLocationResult(result: LocationResult) {
                val location = result.lastLocation ?: return
                val fix = LocationFix(
                    latitude = location.latitude,
                    longitude = location.longitude,
                    bearing = if (location.hasBearing()) location.bearing.toDouble() else null,
                    speed = if (location.hasSpeed()) location.speed.toDouble() else null,
                    accuracy = if (location.hasAccuracy()) location.accuracy.toDouble() else null,
                    timeEpochSec = location.time / 1000,
                )
                serviceScope.launch { tripReporter.report(trip, fix) }
            }

            override fun onLocationAvailability(availability: LocationAvailability) {
                tripReporter.gpsAvailable(availability.isLocationAvailable)
            }
        }

        try {
            fusedLocationClient.requestLocationUpdates(request, callback, mainLooper)
            locationCallback = callback
        } catch (e: SecurityException) {
            // Background restart without a background-location grant: fall back
            // to the degraded "tap to resume" notification and idle. MainActivity
            // calls ServiceController.startTracking() again once foregrounded.
            showPausedNotification()
        }
    }

    private fun showPausedNotification() {
        locationCallback = null
        val manager = getSystemService(NotificationManager::class.java) ?: return
        manager.notify(TRACKING_NOTIFICATION_ID, TrackingNotification.buildPaused(this))
    }

    private fun registerNetworkCallback() {
        val manager = getSystemService(ConnectivityManager::class.java) ?: return
        val callback = object : ConnectivityManager.NetworkCallback() {
            override fun onLost(network: Network) {
                trackingRepository.update {
                    if (it.problem == TrackingProblem.NONE) it.copy(problem = TrackingProblem.NO_NETWORK) else it
                }
            }
        }
        manager.registerDefaultNetworkCallback(callback)
        connectivityManager = manager
        networkCallback = callback
    }

    private fun refreshNotification(problem: TrackingProblem) {
        val manager = getSystemService(NotificationManager::class.java) ?: return
        val notification = if (locationCallback == null) {
            TrackingNotification.buildPaused(this)
        } else {
            TrackingNotification.buildActive(this, problem)
        }
        manager.notify(TRACKING_NOTIFICATION_ID, notification)
    }

    override fun onDestroy() {
        locationCallback?.let { fusedLocationClient.removeLocationUpdates(it) }
        networkCallback?.let { connectivityManager?.unregisterNetworkCallback(it) }
        trackingRepository.update { TrackingState() }
        serviceScope.cancel()
        super.onDestroy()
    }
}
