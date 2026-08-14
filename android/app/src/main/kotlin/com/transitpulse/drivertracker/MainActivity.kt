package com.transitpulse.drivertracker

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.lifecycle.lifecycleScope
import com.transitpulse.drivertracker.data.TripStateStore
import com.transitpulse.drivertracker.service.ServiceController
import com.transitpulse.drivertracker.ui.AppNav
import com.transitpulse.drivertracker.ui.theme.AppTheme
import dagger.hilt.android.AndroidEntryPoint
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import javax.inject.Inject

@AndroidEntryPoint
class MainActivity : ComponentActivity() {

    @Inject lateinit var serviceController: ServiceController

    @Inject lateinit var tripStateStore: TripStateStore

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent { AppTheme { AppNav() } }
    }

    override fun onResume() {
        super.onResume()
        // If tracking was paused by a background restart without a background
        // location grant, coming back to the foreground is a safe point to
        // retry: re-issuing the start intent makes the service attempt
        // location updates again now that we're in the foreground.
        lifecycleScope.launch {
            if (tripStateStore.activeTrip.first() != null) {
                serviceController.startTracking()
            }
        }
    }
}
