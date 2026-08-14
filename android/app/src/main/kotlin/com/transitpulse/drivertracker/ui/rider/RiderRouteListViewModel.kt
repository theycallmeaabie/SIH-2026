package com.transitpulse.drivertracker.ui.rider

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.api.RouteDto
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import javax.inject.Inject

sealed interface RiderRoutesUiState {
    data object Loading : RiderRoutesUiState
    data class Loaded(val routes: List<RouteDto>) : RiderRoutesUiState
    data class Error(val retry: Boolean = true) : RiderRoutesUiState
}

@HiltViewModel
class RiderRouteListViewModel @Inject constructor(
    private val repository: RouteRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow<RiderRoutesUiState>(RiderRoutesUiState.Loading)
    val uiState: StateFlow<RiderRoutesUiState> = _uiState.asStateFlow()

    init { load() }

    fun retry() = load()

    private fun load() {
        _uiState.value = RiderRoutesUiState.Loading
        viewModelScope.launch {
            repository.routes().fold(
                onSuccess = { routes -> _uiState.value = RiderRoutesUiState.Loaded(routes) },
                onFailure = { _uiState.value = RiderRoutesUiState.Error() },
            )
        }
    }
}
