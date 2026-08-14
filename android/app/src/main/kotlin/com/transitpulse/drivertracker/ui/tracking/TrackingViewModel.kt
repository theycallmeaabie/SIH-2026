package com.transitpulse.drivertracker.ui.tracking

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.transitpulse.drivertracker.data.ActiveTrip
import com.transitpulse.drivertracker.data.TrackingRepository
import com.transitpulse.drivertracker.data.TrackingState
import com.transitpulse.drivertracker.data.TripRepository
import com.transitpulse.drivertracker.data.TripStateStore
import com.transitpulse.drivertracker.service.ServiceController
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class TrackingUiState(
    val tracking: TrackingState = TrackingState(),
    val activeTrip: ActiveTrip? = null,
    val endTripFailed: Boolean = false,
)

@HiltViewModel
class TrackingViewModel @Inject constructor(
    private val trackingRepository: TrackingRepository,
    private val tripStateStore: TripStateStore,
    private val tripRepository: TripRepository,
    private val serviceController: ServiceController,
) : ViewModel() {
    private val _uiState = MutableStateFlow(TrackingUiState())
    val uiState: StateFlow<TrackingUiState> = _uiState.asStateFlow()

    init {
        combine(trackingRepository.state, tripStateStore.activeTrip) { tracking, trip -> tracking to trip }
            .onEach { (tracking, trip) -> _uiState.update { it.copy(tracking = tracking, activeTrip = trip) } }
            .launchIn(viewModelScope)
    }

    fun onEndTrip(onEnded: () -> Unit) {
        val trip = _uiState.value.activeTrip ?: return
        viewModelScope.launch {
            val result = tripRepository.end(trip.tripDbId)
            result.fold(
                onSuccess = {
                    serviceController.stopTracking()
                    onEnded()
                },
                onFailure = { _uiState.update { it.copy(endTripFailed = true) } },
            )
        }
    }

    fun onEndTripLocally(onEnded: () -> Unit) {
        viewModelScope.launch {
            tripStateStore.clearActiveTrip()
            serviceController.stopTracking()
            _uiState.update { it.copy(endTripFailed = false) }
            onEnded()
        }
    }

    fun dismissEndTripError() = _uiState.update { it.copy(endTripFailed = false) }
}
