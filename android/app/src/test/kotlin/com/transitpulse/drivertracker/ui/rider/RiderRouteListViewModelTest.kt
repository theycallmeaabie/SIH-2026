package com.transitpulse.drivertracker.ui.rider

import app.cash.turbine.test
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.api.ApiFactory

class RiderRouteListViewModelTest {
    @Test
    fun `loads routes on init`() = runTest {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""[{"id":"osm-1","name":"Route 24"}]"""))
        val vm = RiderRouteListViewModel(RouteRepository(ApiFactory { null }.create(server.url("/").toString())))

        vm.uiState.test {
            var state = awaitItem()
            while (state is RiderRoutesUiState.Loading) state = awaitItem()
            val loaded = state as RiderRoutesUiState.Loaded
            assertEquals(1, loaded.routes.size)
            assertEquals("osm-1", loaded.routes[0].id)
            cancelAndIgnoreRemainingEvents()
        }
        server.shutdown()
    }

    @Test
    fun `maps failure to error state`() = runTest {
        val server = MockWebServer().apply { start() }
        server.shutdown()
        val vm = RiderRouteListViewModel(RouteRepository(ApiFactory { null }.create(server.url("/").toString())))

        vm.uiState.test {
            var state = awaitItem()
            while (state is RiderRoutesUiState.Loading) state = awaitItem()
            assertTrue(state is RiderRoutesUiState.Error)
            cancelAndIgnoreRemainingEvents()
        }
    }
}
