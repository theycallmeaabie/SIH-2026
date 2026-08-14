package com.transitpulse.drivertracker.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.navigation.NavType
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument
import com.transitpulse.drivertracker.data.SessionStore
import com.transitpulse.drivertracker.data.TripStateStore
import com.transitpulse.drivertracker.ui.login.LoginScreen
import com.transitpulse.drivertracker.ui.rider.RiderRouteListScreen
import com.transitpulse.drivertracker.ui.rider.RiderTrackingScreen
import com.transitpulse.drivertracker.ui.roleselect.RoleSelectScreen
import com.transitpulse.drivertracker.ui.tracking.TrackingScreen
import com.transitpulse.drivertracker.ui.trip.TripSetupScreen
import com.transitpulse.drivertracker.ui.vehicles.VehicleScreen
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import javax.inject.Inject

object Routes {
    const val ROLE_SELECT = "role_select"
    const val LOGIN = "login"
    const val VEHICLES = "vehicles"
    const val TRIP_SETUP = "trip/{vehicleId}"
    const val TRACKING = "tracking"
    const val RIDER_ROUTES = "rider/routes"
    const val RIDER_TRACKING = "rider/{routeId}/track"

    fun tripSetup(vehicleId: String) = "trip/$vehicleId"
    fun riderTracking(routeId: String) = "rider/$routeId/track"
}

sealed interface StartDestination {
    data object RoleSelect : StartDestination
    data object Login : StartDestination
    data object Vehicles : StartDestination
    data object Tracking : StartDestination
}

@HiltViewModel
class AppNavViewModel @Inject constructor(
    sessionStore: SessionStore,
    private val tripStateStore: TripStateStore,
    private val clock: () -> Long,
) : ViewModel() {
    val startDestination: StateFlow<StartDestination?> =
        combine(sessionStore.session, tripStateStore.activeTrip) { session, activeTrip ->
            when {
                activeTrip != null -> StartDestination.Tracking
                session.hasFreshToken(clock()) -> StartDestination.Vehicles
                else -> StartDestination.RoleSelect
            }
        }.stateIn(viewModelScope, SharingStarted.Eagerly, null)

    // Re-authenticating from the tracking screen's "session expired" action
    // must return to tracking, not drop the driver back at vehicle
    // selection — the active trip is untouched by AUTH_EXPIRED.
    suspend fun hasActiveTrip(): Boolean = tripStateStore.activeTrip.first() != null
}

@Composable
fun AppNav(navViewModel: AppNavViewModel = hiltViewModel()) {
    val startDestination by navViewModel.startDestination.collectAsState()
    val resolved = startDestination ?: return

    val navController = rememberNavController()
    val startRoute = when (resolved) {
        StartDestination.RoleSelect -> Routes.ROLE_SELECT
        StartDestination.Login -> Routes.LOGIN
        StartDestination.Vehicles -> Routes.VEHICLES
        StartDestination.Tracking -> Routes.TRACKING
    }

    NavHost(navController = navController, startDestination = startRoute) {
        composable(Routes.ROLE_SELECT) {
            RoleSelectScreen(
                onDriverSelected = { navController.navigate(Routes.LOGIN) },
                onUserSelected = { navController.navigate(Routes.RIDER_ROUTES) },
            )
        }
        composable(Routes.LOGIN) {
            val scope = rememberCoroutineScope()
            LoginScreen(
                onLoggedIn = {
                    scope.launch {
                        val destination = if (navViewModel.hasActiveTrip()) Routes.TRACKING else Routes.VEHICLES
                        navController.navigate(destination) {
                            popUpTo(Routes.LOGIN) { inclusive = true }
                        }
                    }
                },
            )
        }
        composable(Routes.VEHICLES) {
            VehicleScreen(
                onVehicleSelected = { vehicleId ->
                    navController.navigate(Routes.tripSetup(vehicleId))
                },
            )
        }
        composable(
            Routes.TRIP_SETUP,
            arguments = listOf(navArgument("vehicleId") { type = NavType.StringType }),
        ) { backStackEntry ->
            val vehicleId = backStackEntry.arguments?.getString("vehicleId").orEmpty()
            TripSetupScreen(
                vehicleId = vehicleId,
                onTripStarted = {
                    navController.navigate(Routes.TRACKING) {
                        popUpTo(Routes.VEHICLES) { inclusive = true }
                    }
                },
            )
        }
        composable(Routes.TRACKING) {
            TrackingScreen(
                onTripEnded = {
                    navController.navigate(Routes.VEHICLES) {
                        popUpTo(Routes.TRACKING) { inclusive = true }
                    }
                },
                onSessionExpired = {
                    navController.navigate(Routes.LOGIN) {
                        popUpTo(Routes.TRACKING) { inclusive = true }
                    }
                },
            )
        }
        composable(Routes.RIDER_ROUTES) {
            RiderRouteListScreen(
                onRouteSelected = { routeId -> navController.navigate(Routes.riderTracking(routeId)) },
            )
        }
        composable(
            Routes.RIDER_TRACKING,
            arguments = listOf(navArgument("routeId") { type = NavType.StringType }),
        ) { backStackEntry ->
            val routeId = backStackEntry.arguments?.getString("routeId").orEmpty()
            RiderTrackingScreen(routeId = routeId)
        }
    }
}
