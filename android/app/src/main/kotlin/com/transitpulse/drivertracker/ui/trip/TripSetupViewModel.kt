package com.transitpulse.drivertracker.ui.trip

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.transitpulse.drivertracker.data.ApiError
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.TripRepository
import com.transitpulse.drivertracker.data.TripStateStore
import com.transitpulse.drivertracker.data.api.RouteDto
import com.transitpulse.drivertracker.service.ServiceController
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

enum class TripError { NOT_ASSIGNED, TRIP_ACTIVE, NETWORK, OTHER }

data class TripSetupUiState(
    val routeId: String = "",
    val serviceTripId: String = "",
    val recentRoutes: List<String> = emptyList(),
    val availableRoutes: List<RouteDto> = emptyList(),
    val loading: Boolean = false,
    val error: TripError? = null,
)

@HiltViewModel
class TripSetupViewModel @Inject constructor(
    private val tripRepository: TripRepository,
    private val tripStateStore: TripStateStore,
    private val serviceController: ServiceController,
    private val routeRepository: RouteRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow(TripSetupUiState())
    val uiState: StateFlow<TripSetupUiState> = _uiState.asStateFlow()

    init {
        tripStateStore.recentRoutes
            .onEach { routes -> _uiState.update { it.copy(recentRoutes = routes) } }
            .launchIn(viewModelScope)
        viewModelScope.launch {
            routeRepository.routes().onSuccess { routes ->
                _uiState.update { it.copy(availableRoutes = routes) }
            }
        }
    }

    fun onRouteIdChange(value: String) = _uiState.update { it.copy(routeId = value, error = null) }
    fun onServiceTripIdChange(value: String) = _uiState.update { it.copy(serviceTripId = value, error = null) }

    fun onStartTrip(vehicleId: String, onStarted: () -> Unit) {
        val state = _uiState.value
        if (state.routeId.isBlank()) {
            _uiState.update { it.copy(error = TripError.OTHER) }
            return
        }

        _uiState.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            val result = tripRepository.start(vehicleId, state.routeId, state.serviceTripId)
            result.fold(
                onSuccess = {
                    _uiState.update { it.copy(loading = false) }
                    serviceController.startTracking()
                    onStarted()
                },
                onFailure = { error ->
                    val mapped = when (error) {
                        is ApiError.NotAssigned -> TripError.NOT_ASSIGNED
                        is ApiError.TripAlreadyActive -> TripError.TRIP_ACTIVE
                        is ApiError.Other -> if (error.msg == "network") TripError.NETWORK else TripError.OTHER
                        else -> TripError.OTHER
                    }
                    _uiState.update { it.copy(loading = false, error = mapped) }
                },
            )
        }
    }
}
