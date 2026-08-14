package com.transitpulse.drivertracker.di

import android.content.Context
import com.transitpulse.drivertracker.data.DataStoreSessionStore
import com.transitpulse.drivertracker.data.DataStoreTripStateStore
import com.transitpulse.drivertracker.data.Session
import com.transitpulse.drivertracker.data.SessionStore
import com.transitpulse.drivertracker.data.TripStateStore
import com.transitpulse.drivertracker.data.api.ApiFactory
import com.transitpulse.drivertracker.data.api.TrackerApi
import com.transitpulse.drivertracker.service.ServiceController
import com.transitpulse.drivertracker.service.ServiceControllerImpl
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import javax.inject.Singleton

/** Default backend URL for the Android emulator's loopback to the host machine. */
const val DEFAULT_SERVER_URL = "http://10.0.2.2:8080/"

/** Latest known session, refreshed continuously so synchronous callers (the auth
 * interceptor's token provider, the TrackerApi provider's base URL) never have
 * to suspend for a DataStore read. */
class SessionCache {
    @Volatile
    var current: Session = Session(null, null, null)
}

@Module
@InstallIn(SingletonComponent::class)
object AppModule {

    @Provides
    @Singleton
    fun provideSessionStore(@ApplicationContext context: Context): SessionStore =
        DataStoreSessionStore(context)

    @Provides
    @Singleton
    fun provideTripStateStore(@ApplicationContext context: Context): TripStateStore =
        DataStoreTripStateStore(context)

    @Provides
    @Singleton
    fun provideApplicationScope(): CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    @Provides
    @Singleton
    fun provideClock(): () -> Long = { System.currentTimeMillis() / 1000 }

    @Provides
    @Singleton
    fun provideSessionCache(sessionStore: SessionStore, appScope: CoroutineScope): SessionCache {
        val cache = SessionCache()
        sessionStore.session.onEach { cache.current = it }.launchIn(appScope)
        return cache
    }

    @Provides
    @Singleton
    fun provideApiFactory(sessionCache: SessionCache): ApiFactory =
        ApiFactory { sessionCache.current.token }

    // Not @Singleton: each injection rebuilds the Retrofit client against the
    // currently known server URL, since Hilt would otherwise cache a stale one.
    @Provides
    fun provideTrackerApi(apiFactory: ApiFactory, sessionCache: SessionCache): TrackerApi =
        apiFactory.create(sessionCache.current.serverUrl ?: DEFAULT_SERVER_URL)

    @Provides
    @Singleton
    fun provideServiceController(impl: ServiceControllerImpl): ServiceController = impl
}
