package com.transitpulse.drivertracker.ui

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import com.transitpulse.drivertracker.data.ActiveTrip
import com.transitpulse.drivertracker.data.TrackingProblem
import com.transitpulse.drivertracker.data.TrackingState
import com.transitpulse.drivertracker.ui.login.LoginCallbacks
import com.transitpulse.drivertracker.ui.login.LoginScreenContent
import com.transitpulse.drivertracker.ui.login.LoginUiState
import com.transitpulse.drivertracker.ui.theme.AppTheme
import com.transitpulse.drivertracker.ui.tracking.TrackingCallbacks
import com.transitpulse.drivertracker.ui.tracking.TrackingScreenContent
import com.transitpulse.drivertracker.ui.tracking.TrackingUiState
import org.junit.Rule
import org.junit.Test

class ScreenFlowTest {
    @get:Rule
    val compose = createComposeRule()

    @Test
    fun loginScreen_disablesButtonWhileLoading() {
        compose.setContent {
            AppTheme {
                LoginScreenContent(
                    state = LoginUiState(loading = true),
                    callbacks = LoginCallbacks(
                        onServerUrlChange = {},
                        onEmailChange = {},
                        onPasswordChange = {},
                        onLogin = {},
                    ),
                )
            }
        }

        compose.onNodeWithText("Log in").assertIsNotEnabled()
    }

    @Test
    fun trackingScreen_showsConnectedStatus() {
        compose.setContent {
            AppTheme {
                TrackingScreenContent(
                    state = TrackingUiState(
                        tracking = TrackingState(active = true, problem = TrackingProblem.NONE),
                        activeTrip = ActiveTrip(1L, "loc-1", "bus-1", "5", 0L),
                    ),
                    callbacks = TrackingCallbacks(
                        onEndTrip = {},
                        onEndTripLocally = {},
                        onDismissEndTripError = {},
                        onSessionExpiredLogin = {},
                    ),
                )
            }
        }

        compose.onNodeWithText("Tracking – Connected").assertIsDisplayed()
    }

    @Test
    fun trackingScreen_endTripShowsConfirmation() {
        compose.setContent {
            AppTheme {
                TrackingScreenContent(
                    state = TrackingUiState(
                        tracking = TrackingState(active = true, problem = TrackingProblem.NONE),
                        activeTrip = ActiveTrip(1L, "loc-1", "bus-1", "5", 0L),
                    ),
                    callbacks = TrackingCallbacks(
                        onEndTrip = {},
                        onEndTripLocally = {},
                        onDismissEndTripError = {},
                        onSessionExpiredLogin = {},
                    ),
                )
            }
        }

        compose.onNodeWithText("End trip").performClick()

        compose.onNodeWithText("End this trip?").assertIsDisplayed()
    }
}
