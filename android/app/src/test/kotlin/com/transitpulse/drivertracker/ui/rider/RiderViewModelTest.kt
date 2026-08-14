package com.transitpulse.drivertracker.ui.rider

import app.cash.turbine.test
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.api.ApiFactory

@OptIn(ExperimentalCoroutinesApi::class)
class RiderViewModelTest {
    private val dispatcher = StandardTestDispatcher()

    @Before
    fun setUp() = Dispatchers.setMain(dispatcher)

    @After
    fun tearDown() = Dispatchers.resetMain()

    @Test
    fun `start loads stops and highlights the nearest stop to the vehicle`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.enqueue(
            MockResponse().setBody(
                """[{"seq":0,"name":"Sector 17","latitude":30.70,"longitude":76.70},
                    {"seq":1,"name":"PGI","latitude":30.75,"longitude":76.75}]""",
            ),
        )
        server.enqueue(
            MockResponse().setBody(
                """[{"vehicle_id":"bus-1","trip_id":"osm-1","latitude":30.701,"longitude":76.701,"timestamp":1000}]""",
            ),
        )
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))
        val vm = RiderViewModel(repo)

        vm.uiState.test {
            awaitItem() // initial state
            vm.start("osm-1")
            var state = awaitItem()
            while (state.loading || state.nearestStopSeq == null) state = awaitItem()
            assertEquals(0, state.nearestStopSeq)
            assertEquals(1, state.vehiclePositions.size)
            cancelAndIgnoreRemainingEvents()
        }
        server.shutdown()
    }

    @Test
    fun `start filters positions to the requested route`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""[{"seq":0,"name":"Sector 17","latitude":30.70,"longitude":76.70}]"""))
        server.enqueue(
            MockResponse().setBody(
                """[{"vehicle_id":"bus-1","trip_id":"osm-1","latitude":30.70,"longitude":76.70,"timestamp":1000},
                    {"vehicle_id":"bus-2","trip_id":"osm-2","latitude":30.71,"longitude":76.71,"timestamp":1000}]""",
            ),
        )
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))
        val vm = RiderViewModel(repo)

        vm.uiState.test {
            awaitItem()
            vm.start("osm-1")
            var state = awaitItem()
            while (state.loading || state.vehiclePositions.isEmpty()) state = awaitItem()
            assertEquals(1, state.vehiclePositions.size)
            assertEquals("bus-1", state.vehiclePositions[0].vehicleId)
            cancelAndIgnoreRemainingEvents()
        }
        server.shutdown()
    }

    @Test
    fun `stops load failure sets the error flag`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.shutdown()
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))
        val vm = RiderViewModel(repo)

        vm.uiState.test {
            awaitItem()
            vm.start("osm-1")
            var state = awaitItem()
            while (state.loading) state = awaitItem()
            assertTrue(state.error)
            cancelAndIgnoreRemainingEvents()
        }
    }

    @Test
    fun `haversineMeters returns near-zero for the same point and grows with distance`() {
        val same = haversineMeters(30.70, 76.70, 30.70, 76.70)
        val far = haversineMeters(30.70, 76.70, 30.75, 76.75)
        assertEquals(0.0, same, 0.01)
        assertTrue(far > same)
    }
}
