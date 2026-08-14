package com.transitpulse.drivertracker.ui.vehicles

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import com.transitpulse.drivertracker.R
import com.transitpulse.drivertracker.data.api.VehicleDto

@Composable
fun VehicleScreen(onVehicleSelected: (String) -> Unit, viewModel: VehicleViewModel = hiltViewModel()) {
    val state by viewModel.uiState.collectAsState()

    LaunchedEffect(state) {
        val loaded = state as? VehiclesUiState.Loaded
        if (loaded != null && loaded.vehicles.size == 1) {
            onVehicleSelected(loaded.vehicles[0].id)
        }
    }

    VehicleScreenContent(state = state, onVehicleSelected = onVehicleSelected, onRetry = viewModel::retry)
}

@Composable
fun VehicleScreenContent(
    state: VehiclesUiState,
    onVehicleSelected: (String) -> Unit,
    onRetry: () -> Unit,
) {
    Scaffold { innerPadding ->
        Box(modifier = Modifier.fillMaxSize().padding(innerPadding).padding(16.dp)) {
            when (state) {
                is VehiclesUiState.Loading -> {
                    Column(
                        modifier = Modifier.fillMaxSize(),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                    ) {
                        CircularProgressIndicator()
                        Text(stringResource(R.string.vehicles_loading), modifier = Modifier.padding(top = 16.dp))
                    }
                }

                is VehiclesUiState.Loaded -> {
                    if (state.vehicles.isEmpty()) {
                        Column(
                            modifier = Modifier.fillMaxSize(),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.Center,
                        ) {
                            Text(stringResource(R.string.vehicles_empty_title), style = MaterialTheme.typography.titleLarge)
                            Text(
                                stringResource(R.string.vehicles_empty_message),
                                modifier = Modifier.padding(top = 8.dp),
                            )
                        }
                    } else {
                        Column(modifier = Modifier.fillMaxSize()) {
                            Text(stringResource(R.string.vehicles_title), style = MaterialTheme.typography.headlineMedium)
                            LazyColumn(modifier = Modifier.padding(top = 16.dp)) {
                                items(state.vehicles, key = { it.id }) { vehicle ->
                                    VehicleRow(vehicle = vehicle, onClick = { onVehicleSelected(vehicle.id) })
                                }
                            }
                        }
                    }
                }

                is VehiclesUiState.Error -> {
                    Column(
                        modifier = Modifier.fillMaxSize(),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                    ) {
                        Text(stringResource(R.string.vehicles_error_message))
                        Button(
                            onClick = onRetry,
                            modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 16.dp),
                        ) {
                            Text(stringResource(R.string.action_retry))
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun VehicleRow(vehicle: VehicleDto, onClick: () -> Unit) {
    Card(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(vertical = 4.dp),
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Text(vehicle.label, style = MaterialTheme.typography.titleMedium)
        }
    }
}
