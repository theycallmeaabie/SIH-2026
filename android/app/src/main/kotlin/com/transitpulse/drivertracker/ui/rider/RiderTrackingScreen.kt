package com.transitpulse.drivertracker.ui.rider

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.hilt.navigation.compose.hiltViewModel
import com.transitpulse.drivertracker.R
import com.transitpulse.drivertracker.data.api.StopDto
import org.osmdroid.tileprovider.tilesource.TileSourceFactory
import org.osmdroid.util.GeoPoint
import org.osmdroid.views.MapView
import org.osmdroid.views.overlay.CopyrightOverlay
import org.osmdroid.views.overlay.Marker
import org.osmdroid.views.overlay.Polyline

@Composable
fun RiderTrackingScreen(routeId: String, viewModel: RiderViewModel = hiltViewModel()) {
    val state by viewModel.uiState.collectAsState()
    LaunchedEffect(routeId) { viewModel.start(routeId) }
    RiderTrackingScreenContent(state = state)
}

@Composable
fun RiderTrackingScreenContent(state: RiderUiState) {
    Scaffold { innerPadding ->
        Column(modifier = Modifier.fillMaxSize().padding(innerPadding)) {
            when {
                state.loading -> {
                    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator()
                    }
                }
                state.error -> {
                    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        Text(stringResource(R.string.rider_tracking_error_message))
                    }
                }
                else -> {
                    RiderMap(state = state, modifier = Modifier.fillMaxWidth().weight(1f))
                    if (state.vehiclePositions.isEmpty()) {
                        Text(
                            stringResource(R.string.rider_tracking_no_vehicles_message),
                            modifier = Modifier.padding(16.dp),
                        )
                    }
                    LazyColumn(modifier = Modifier.weight(1f)) {
                        items(state.stops, key = { it.seq }) { stop ->
                            StopRow(stop = stop, isNearest = stop.seq == state.nearestStopSeq)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun RiderMap(state: RiderUiState, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    AndroidView(
        modifier = modifier,
        factory = {
            MapView(context).apply {
                setTileSource(TileSourceFactory.MAPNIK)
                setMultiTouchControls(true)
                controller.setZoom(14.0)
            }
        },
        update = { mapView ->
            mapView.overlays.clear()
            mapView.overlays.add(CopyrightOverlay(context))
            if (state.stops.isNotEmpty()) {
                val points = state.stops.map { GeoPoint(it.latitude, it.longitude) }
                mapView.overlays.add(Polyline().apply { setPoints(points) })
                state.stops.forEach { stop ->
                    mapView.overlays.add(
                        Marker(mapView).apply {
                            position = GeoPoint(stop.latitude, stop.longitude)
                            title = stop.name
                        },
                    )
                }
                mapView.controller.setCenter(points[points.size / 2])
            }
            state.vehiclePositions.forEach { vehiclePosition ->
                mapView.overlays.add(
                    Marker(mapView).apply {
                        position = GeoPoint(vehiclePosition.latitude, vehiclePosition.longitude)
                        title = vehiclePosition.vehicleId
                    },
                )
            }
            mapView.invalidate()
        },
    )
}

@Composable
private fun StopRow(stop: StopDto, isNearest: Boolean) {
    Column(modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp)) {
        Text(
            text = stop.name,
            style = if (isNearest) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyLarge,
            color = if (isNearest) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
        )
    }
}
