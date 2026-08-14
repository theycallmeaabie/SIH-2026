package com.transitpulse.drivertracker.ui.rider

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
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import com.transitpulse.drivertracker.R
import com.transitpulse.drivertracker.data.api.RouteDto

@Composable
fun RiderRouteListScreen(
    onRouteSelected: (String) -> Unit,
    viewModel: RiderRouteListViewModel = hiltViewModel(),
) {
    val state by viewModel.uiState.collectAsState()
    RiderRouteListScreenContent(state = state, onRouteSelected = onRouteSelected, onRetry = viewModel::retry)
}

@Composable
fun RiderRouteListScreenContent(
    state: RiderRoutesUiState,
    onRouteSelected: (String) -> Unit,
    onRetry: () -> Unit,
) {
    Scaffold { innerPadding ->
        Box(modifier = Modifier.fillMaxSize().padding(innerPadding).padding(16.dp)) {
            when (state) {
                is RiderRoutesUiState.Loading -> {
                    Column(
                        modifier = Modifier.fillMaxSize(),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                    ) {
                        CircularProgressIndicator()
                        Text(stringResource(R.string.rider_routes_loading), modifier = Modifier.padding(top = 16.dp))
                    }
                }

                is RiderRoutesUiState.Loaded -> {
                    if (state.routes.isEmpty()) {
                        Column(
                            modifier = Modifier.fillMaxSize(),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.Center,
                        ) {
                            Text(stringResource(R.string.rider_routes_empty_title), style = MaterialTheme.typography.titleLarge)
                        }
                    } else {
                        Column(modifier = Modifier.fillMaxSize()) {
                            Text(stringResource(R.string.rider_routes_title), style = MaterialTheme.typography.headlineMedium)
                            LazyColumn(modifier = Modifier.padding(top = 16.dp)) {
                                items(state.routes, key = { it.id }) { route ->
                                    RouteRow(route = route, onClick = { onRouteSelected(route.id) })
                                }
                            }
                        }
                    }
                }

                is RiderRoutesUiState.Error -> {
                    Column(
                        modifier = Modifier.fillMaxSize(),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                    ) {
                        Text(stringResource(R.string.rider_routes_error_message))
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
private fun RouteRow(route: RouteDto, onClick: () -> Unit) {
    Card(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(vertical = 4.dp),
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Text(route.name, style = MaterialTheme.typography.titleMedium)
        }
    }
}
