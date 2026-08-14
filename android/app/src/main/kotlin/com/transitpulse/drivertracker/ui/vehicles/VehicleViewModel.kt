package com.transitpulse.drivertracker.ui.vehicles

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.transitpulse.drivertracker.data.VehicleRepository
import com.transitpulse.drivertracker.data.api.VehicleDto
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import javax.inject.Inject

sealed interface VehiclesUiState {
    data object Loading : VehiclesUiState
    data class Loaded(val vehicles: List<VehicleDto>) : VehiclesUiState
    data class Error(val retry: Boolean = true) : VehiclesUiState
}

@HiltViewModel
class VehicleViewModel @Inject constructor(
    private val vehicleRepository: VehicleRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow<VehiclesUiState>(VehiclesUiState.Loading)
    val uiState: StateFlow<VehiclesUiState> = _uiState.asStateFlow()

    init {
        load()
    }

    fun retry() = load()

    private fun load() {
        _uiState.value = VehiclesUiState.Loading
        viewModelScope.launch {
            vehicleRepository.myVehicles().fold(
                onSuccess = { vehicles -> _uiState.value = VehiclesUiState.Loaded(vehicles) },
                onFailure = { _uiState.value = VehiclesUiState.Error() },
            )
        }
    }
}
