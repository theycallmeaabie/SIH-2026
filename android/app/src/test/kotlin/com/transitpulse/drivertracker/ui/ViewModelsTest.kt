package com.transitpulse.drivertracker.ui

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
import com.transitpulse.drivertracker.data.AuthRepository
import com.transitpulse.drivertracker.data.FakeSessionStore
import com.transitpulse.drivertracker.data.FakeTripStateStore
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.TripRepository
import com.transitpulse.drivertracker.data.api.ApiFactory
import com.transitpulse.drivertracker.service.ServiceController
import com.transitpulse.drivertracker.ui.login.LoginError
import com.transitpulse.drivertracker.ui.login.LoginViewModel
import com.transitpulse.drivertracker.ui.trip.TripError
import com.transitpulse.drivertracker.ui.trip.TripSetupViewModel

private class FakeServiceController : ServiceController {
    var startCalls = 0
    var stopCalls = 0
    override fun startTracking() { startCalls++ }
    override fun stopTracking() { stopCalls++ }
}

@OptIn(ExperimentalCoroutinesApi::class)
class ViewModelsTest {
    private val dispatcher = StandardTestDispatcher()

    @Before
    fun setUp() = Dispatchers.setMain(dispatcher)

    @After
    fun tearDown() = Dispatchers.resetMain()

    @Test
    fun `login rejects blank fields without calling network`() = runTest(dispatcher) {
        val vm = LoginViewModel(AuthRepository(FakeSessionStore(), ApiFactory { null }, clock = { 0L }))
        vm.onServerUrlChange(""); vm.onEmailChange(""); vm.onPasswordChange("")
        var succeeded = false
        vm.onLogin { succeeded = true }
        dispatcher.scheduler.advanceUntilIdle()
        assertTrue(!succeeded)
        assertEquals(LoginError.OTHER, vm.uiState.value.error)
    }

    @Test
    fun `login success invokes callback`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""{"token":"jwt"}"""))
        val vm = LoginViewModel(AuthRepository(FakeSessionStore(), ApiFactory { null }, clock = { 0L }))
        vm.onServerUrlChange(server.url("/").toString())
        vm.onEmailChange("d@example.com")
        vm.onPasswordChange("pw")
        var succeeded = false
        // The MockWebServer response resumes the login coroutine from a real
        // OkHttp thread, not from `dispatcher` — advanceUntilIdle() only
        // drains work already queued on the test scheduler and returns
        // immediately, so it can race ahead of that resumption. Observing
        // uiState via Turbine instead genuinely suspends/waits for it.
        vm.uiState.test {
            awaitItem() // initial state
            vm.onLogin { succeeded = true }
            var state = awaitItem()
            while (state.loading) state = awaitItem()
            cancelAndIgnoreRemainingEvents()
        }
        assertTrue(succeeded)
        server.shutdown()
    }

    @Test
    fun `trip setup maps 403 to NOT_ASSIGNED error`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("[]")) // routes() called from init
        server.enqueue(MockResponse().setResponseCode(403).setBody("""{"error":"not assigned"}"""))
        val store = FakeTripStateStore()
        val repo = TripRepository(ApiFactory { "jwt" }.create(server.url("/").toString()), store, clock = { 0L })
        val routeRepo = RouteRepository(ApiFactory { "jwt" }.create(server.url("/").toString()))
        val vm = TripSetupViewModel(repo, store, FakeServiceController(), routeRepo)
        vm.onRouteIdChange("5")
        vm.uiState.test {
            awaitItem() // initial state
            vm.onStartTrip("bus-1") { }
            var state = awaitItem()
            while (state.loading) state = awaitItem()
            cancelAndIgnoreRemainingEvents()
        }
        assertEquals(TripError.NOT_ASSIGNED, vm.uiState.value.error)
        server.shutdown()
    }

    @Test
    fun `trip setup exposes recent routes`() = runTest(dispatcher) {
        val store = FakeTripStateStore()
        store.addRecentRoute("12"); store.addRecentRoute("5")
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("[]")) // routes() called from init
        val repo = TripRepository(ApiFactory { "jwt" }.create(server.url("/").toString()), store, clock = { 0L })
        val routeRepo = RouteRepository(ApiFactory { "jwt" }.create(server.url("/").toString()))
        val vm = TripSetupViewModel(repo, store, FakeServiceController(), routeRepo)
        vm.uiState.test {
            var state = awaitItem()
            while (state.recentRoutes.isEmpty()) state = awaitItem()
            assertEquals(listOf("5", "12"), state.recentRoutes)
            cancelAndIgnoreRemainingEvents()
        }
        server.shutdown()
    }

    @Test
    fun `trip setup loads available routes`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""[{"id":"osm-1","name":"Route 24"}]"""))
        val store = FakeTripStateStore()
        val repo = TripRepository(ApiFactory { "jwt" }.create(server.url("/").toString()), store, clock = { 0L })
        val routeRepo = RouteRepository(ApiFactory { "jwt" }.create(server.url("/").toString()))
        val vm = TripSetupViewModel(repo, store, FakeServiceController(), routeRepo)
        vm.uiState.test {
            var state = awaitItem()
            while (state.availableRoutes.isEmpty()) state = awaitItem()
            assertEquals("osm-1", state.availableRoutes[0].id)
            cancelAndIgnoreRemainingEvents()
        }
        server.shutdown()
    }
}
