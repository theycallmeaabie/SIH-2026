package com.transitpulse.drivertracker.ui.rider

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.api.StopDto
import com.transitpulse.drivertracker.data.api.VehiclePositionDto
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import javax.inject.Inject
import kotlin.math.atan2
import kotlin.math.cos
import kotlin.math.pow
import kotlin.math.sin
import kotlin.math.sqrt

data class RiderUiState(
    val routeId: String = "",
    val stops: List<StopDto> = emptyList(),
    val vehiclePositions: List<VehiclePositionDto> = emptyList(),
    val nearestStopSeq: Int? = null,
    val loading: Boolean = true,
    val error: Boolean = false,
)

private const val POLL_INTERVAL_MS = 10_000L

@HiltViewModel
class RiderViewModel @Inject constructor(
    private val repository: RouteRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow(RiderUiState())
    val uiState: StateFlow<RiderUiState> = _uiState.asStateFlow()
    private var pollJob: Job? = null

    /** Starts (or restarts, if the route changed) loading stops and polling
     * live positions for [routeId]. Safe to call repeatedly with the same
     * value (e.g. from a recomposition-triggered LaunchedEffect). */
    fun start(routeId: String) {
        if (_uiState.value.routeId == routeId) return
        pollJob?.cancel()
        _uiState.value = RiderUiState(routeId = routeId, loading = true)

        viewModelScope.launch {
            repository.stops(routeId).fold(
                onSuccess = { stops -> _uiState.update { it.copy(stops = stops, loading = false) } },
                onFailure = { _uiState.update { it.copy(loading = false, error = true) } },
            )
            refreshPositions(routeId)
        }
        pollJob = viewModelScope.launch {
            while (isActive) {
                delay(POLL_INTERVAL_MS)
                refreshPositions(routeId)
            }
        }
    }

    private suspend fun refreshPositions(routeId: String) {
        repository.vehiclePositions().onSuccess { positions ->
            val onRoute = positions.filter { it.tripId == routeId }
            _uiState.update { state ->
                state.copy(vehiclePositions = onRoute, nearestStopSeq = nearestStopSeq(state.stops, onRoute))
            }
        }
    }
}

internal fun nearestStopSeq(stops: List<StopDto>, positions: List<VehiclePositionDto>): Int? {
    val vehicle = positions.firstOrNull() ?: return null
    return stops.minByOrNull { haversineMeters(it.latitude, it.longitude, vehicle.latitude, vehicle.longitude) }?.seq
}

internal fun haversineMeters(lat1: Double, lon1: Double, lat2: Double, lon2: Double): Double {
    val earthRadiusMeters = 6_371_000.0
    val dLat = Math.toRadians(lat2 - lat1)
    val dLon = Math.toRadians(lon2 - lon1)
    val a = sin(dLat / 2).pow(2) + cos(Math.toRadians(lat1)) * cos(Math.toRadians(lat2)) * sin(dLon / 2).pow(2)
    val c = 2 * atan2(sqrt(a), sqrt(1 - a))
    return earthRadiusMeters * c
}
