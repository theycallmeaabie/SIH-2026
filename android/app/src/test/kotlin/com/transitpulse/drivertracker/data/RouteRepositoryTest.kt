package com.transitpulse.drivertracker.data

import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import com.transitpulse.drivertracker.data.api.ApiFactory

class RouteRepositoryTest {
    @Test
    fun `routes returns parsed list on success`() = runTest {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""[{"id":"osm-1","name":"Route 24"}]"""))
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))

        val result = repo.routes()

        assertTrue(result.isSuccess)
        assertEquals("osm-1", result.getOrNull()?.first()?.id)
        server.shutdown()
    }

    @Test
    fun `stops returns parsed list on success`() = runTest {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""[{"seq":0,"name":"Sector 17","latitude":30.7,"longitude":76.7}]"""))
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))

        val result = repo.stops("osm-1")

        assertTrue(result.isSuccess)
        assertEquals("Sector 17", result.getOrNull()?.first()?.name)
        server.shutdown()
    }

    @Test
    fun `vehiclePositions maps network failure to ApiError`() = runTest {
        val server = MockWebServer().apply { start() }
        server.shutdown()
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))

        val result = repo.vehiclePositions()

        assertTrue(result.exceptionOrNull() is ApiError.Other)
    }
}
