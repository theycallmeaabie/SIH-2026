package com.transitpulse.drivertracker.ui.trip

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import com.transitpulse.drivertracker.R
import com.transitpulse.drivertracker.data.api.RouteDto
import com.transitpulse.drivertracker.ui.permissions.rememberPermissionFlow

data class TripSetupCallbacks(
    val onRouteIdChange: (String) -> Unit,
    val onServiceTripIdChange: (String) -> Unit,
    val onRecentRouteSelected: (String) -> Unit,
    val onStartTrip: () -> Unit,
)

@Composable
fun TripSetupScreen(
    vehicleId: String,
    onTripStarted: () -> Unit,
    viewModel: TripSetupViewModel = hiltViewModel(),
) {
    val state by viewModel.uiState.collectAsState()
    val permissionFlow = rememberPermissionFlow(onReady = { viewModel.onStartTrip(vehicleId, onTripStarted) })
    TripSetupScreenContent(
        state = state,
        callbacks = TripSetupCallbacks(
            onRouteIdChange = viewModel::onRouteIdChange,
            onServiceTripIdChange = viewModel::onServiceTripIdChange,
            onRecentRouteSelected = viewModel::onRouteIdChange,
            onStartTrip = permissionFlow::start,
        ),
    )
}

@Composable
fun TripSetupScreenContent(state: TripSetupUiState, callbacks: TripSetupCallbacks) {
    Scaffold { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .padding(24.dp)
                .verticalScroll(rememberScrollState()),
        ) {
            Text(stringResource(R.string.trip_setup_title), style = MaterialTheme.typography.headlineMedium)

            Text(
                stringResource(R.string.trip_setup_route_id_label),
                style = MaterialTheme.typography.labelLarge,
                modifier = Modifier.padding(top = 16.dp),
            )
            if (state.availableRoutes.isNotEmpty()) {
                LazyColumn(modifier = Modifier.heightIn(max = 240.dp).padding(top = 8.dp)) {
                    items(state.availableRoutes, key = { it.id }) { route ->
                        RouteOptionRow(
                            route = route,
                            selected = route.id == state.routeId,
                            onClick = { callbacks.onRouteIdChange(route.id) },
                        )
                    }
                }
            } else {
                OutlinedTextField(
                    value = state.routeId,
                    onValueChange = callbacks.onRouteIdChange,
                    label = { Text(stringResource(R.string.trip_setup_route_id_manual_label)) },
                    modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
                )
            }

            OutlinedTextField(
                value = state.serviceTripId,
                onValueChange = callbacks.onServiceTripIdChange,
                label = { Text(stringResource(R.string.trip_setup_service_trip_id_label)) },
                modifier = Modifier.fillMaxWidth().padding(top = 16.dp),
            )

            if (state.recentRoutes.isNotEmpty()) {
                Text(
                    stringResource(R.string.trip_setup_recent_routes_label),
                    style = MaterialTheme.typography.labelLarge,
                    modifier = Modifier.padding(top = 16.dp),
                )
                LazyRow(modifier = Modifier.padding(top = 8.dp)) {
                    items(state.recentRoutes, key = { it }) { route ->
                        AssistChip(
                            onClick = { callbacks.onRecentRouteSelected(route) },
                            label = { Text(route) },
                            modifier = Modifier.padding(end = 8.dp),
                        )
                    }
                }
            }

            state.error?.let { error ->
                val message = when (error) {
                    TripError.NOT_ASSIGNED -> stringResource(R.string.trip_error_not_assigned)
                    TripError.TRIP_ACTIVE -> stringResource(R.string.trip_error_active)
                    TripError.NETWORK -> stringResource(R.string.trip_error_network)
                    TripError.OTHER -> stringResource(R.string.trip_error_other)
                }
                Text(
                    text = message,
                    color = MaterialTheme.colorScheme.error,
                    modifier = Modifier.padding(top = 12.dp),
                )
            }

            Button(
                onClick = callbacks.onStartTrip,
                enabled = !state.loading,
                modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 24.dp),
            ) {
                Text(stringResource(R.string.trip_setup_start_button))
            }
        }
    }
}

@Composable
private fun RouteOptionRow(route: RouteDto, selected: Boolean, onClick: () -> Unit) {
    Card(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(vertical = 4.dp),
        colors = CardDefaults.cardColors(
            containerColor = if (selected) {
                MaterialTheme.colorScheme.primaryContainer
            } else {
                MaterialTheme.colorScheme.surface
            },
        ),
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Text(route.name, style = MaterialTheme.typography.titleMedium)
        }
    }
}
