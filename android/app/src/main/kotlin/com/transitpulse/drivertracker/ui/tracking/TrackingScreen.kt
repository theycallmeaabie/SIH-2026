package com.transitpulse.drivertracker.ui.tracking

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import com.transitpulse.drivertracker.R
import com.transitpulse.drivertracker.data.ActiveTrip
import com.transitpulse.drivertracker.data.TrackingProblem
import com.transitpulse.drivertracker.data.TrackingState
import com.transitpulse.drivertracker.ui.theme.OnStatusColor
import com.transitpulse.drivertracker.ui.theme.StatusAmber
import com.transitpulse.drivertracker.ui.theme.StatusGreen
import com.transitpulse.drivertracker.ui.theme.StatusRed

data class TrackingCallbacks(
    val onEndTrip: () -> Unit,
    val onEndTripLocally: () -> Unit,
    val onDismissEndTripError: () -> Unit,
    val onSessionExpiredLogin: () -> Unit,
)

@Composable
fun TrackingScreen(
    onTripEnded: () -> Unit,
    onSessionExpired: () -> Unit,
    viewModel: TrackingViewModel = hiltViewModel(),
) {
    val state by viewModel.uiState.collectAsState()
    TrackingScreenContent(
        state = state,
        callbacks = TrackingCallbacks(
            onEndTrip = { viewModel.onEndTrip(onTripEnded) },
            onEndTripLocally = { viewModel.onEndTripLocally(onTripEnded) },
            onDismissEndTripError = viewModel::dismissEndTripError,
            onSessionExpiredLogin = onSessionExpired,
        ),
    )
}

@Composable
fun TrackingScreenContent(state: TrackingUiState, callbacks: TrackingCallbacks) {
    var showEndTripConfirm by remember { mutableStateOf(false) }

    Scaffold { innerPadding ->
        Column(modifier = Modifier.fillMaxSize()) {
            StatusBanner(tracking = state.tracking, innerPadding = innerPadding)

            Column(modifier = Modifier.fillMaxSize().padding(24.dp)) {
                state.activeTrip?.let { trip -> TripInfo(trip = trip, tracking = state.tracking) }

                if (state.tracking.problem == TrackingProblem.AUTH_EXPIRED) {
                    Button(
                        onClick = callbacks.onSessionExpiredLogin,
                        modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 16.dp),
                    ) {
                        Text(stringResource(R.string.tracking_session_expired_login_button))
                    }
                }

                if (state.endTripFailed) {
                    Text(
                        stringResource(R.string.tracking_end_trip_failed_message),
                        color = MaterialTheme.colorScheme.error,
                        modifier = Modifier.padding(top = 16.dp),
                    )
                    OutlinedButton(
                        onClick = callbacks.onEndTripLocally,
                        modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 8.dp),
                    ) {
                        Text(stringResource(R.string.tracking_end_trip_locally_button))
                    }
                }

                Button(
                    onClick = { showEndTripConfirm = true },
                    modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 16.dp),
                ) {
                    Text(stringResource(R.string.tracking_end_trip_button))
                }
            }
        }
    }

    if (showEndTripConfirm) {
        AlertDialog(
            onDismissRequest = { showEndTripConfirm = false },
            title = { Text(stringResource(R.string.tracking_end_trip_confirm_title)) },
            text = { Text(stringResource(R.string.tracking_end_trip_confirm_message)) },
            confirmButton = {
                TextButton(onClick = {
                    showEndTripConfirm = false
                    callbacks.onEndTrip()
                }) {
                    Text(stringResource(R.string.tracking_end_trip_confirm_yes))
                }
            },
            dismissButton = {
                TextButton(onClick = { showEndTripConfirm = false }) {
                    Text(stringResource(R.string.action_cancel))
                }
            },
        )
    }
}

@Composable
private fun StatusBanner(tracking: TrackingState, innerPadding: PaddingValues) {
    val (background, label) = when (tracking.problem) {
        TrackingProblem.NONE -> StatusGreen to stringResource(R.string.tracking_status_connected)
        TrackingProblem.NO_NETWORK -> StatusRed to stringResource(R.string.tracking_status_no_network)
        TrackingProblem.NO_GPS -> StatusRed to stringResource(R.string.tracking_status_no_gps)
        TrackingProblem.CLOCK_SKEW -> StatusAmber to stringResource(R.string.tracking_status_clock_skew)
        TrackingProblem.AUTH_EXPIRED -> StatusAmber to stringResource(R.string.tracking_status_auth_expired)
    }
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = innerPadding.calculateTopPadding())
            .heightIn(min = 160.dp)
            .background(background),
        contentAlignment = Alignment.Center,
    ) {
        Text(text = label, color = OnStatusColor, fontSize = 32.sp)
    }
}

@Composable
private fun TripInfo(trip: ActiveTrip, tracking: TrackingState) {
    Column {
        LabeledValue(stringResource(R.string.tracking_vehicle_label), trip.vehicleId)
        LabeledValue(stringResource(R.string.tracking_route_label), trip.routeId)
        LabeledValue(stringResource(R.string.tracking_duration_label), formatDuration(trip.startedAtEpochSec))
        LabeledValue(stringResource(R.string.tracking_fixes_sent_label), tracking.fixesSent.toString())
    }
}

@Composable
private fun LabeledValue(label: String, value: String) {
    Column(modifier = Modifier.padding(top = 8.dp)) {
        Text(label, style = MaterialTheme.typography.labelMedium)
        Text(value, style = MaterialTheme.typography.titleMedium)
    }
}

private fun formatDuration(startedAtEpochSec: Long): String {
    val elapsed = (System.currentTimeMillis() / 1000) - startedAtEpochSec
    val minutes = (elapsed / 60).coerceAtLeast(0)
    val seconds = (elapsed % 60).coerceAtLeast(0)
    return "%02d:%02d".format(minutes, seconds)
}
