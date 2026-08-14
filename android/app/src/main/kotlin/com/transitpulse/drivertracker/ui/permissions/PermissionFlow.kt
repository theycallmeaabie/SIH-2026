package com.transitpulse.drivertracker.ui.permissions

import android.Manifest
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.PowerManager
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.IntentSenderRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.core.content.ContextCompat
import com.google.android.gms.common.api.ResolvableApiException
import com.google.android.gms.location.LocationRequest
import com.google.android.gms.location.LocationServices
import com.google.android.gms.location.LocationSettingsRequest
import com.google.android.gms.location.Priority
import com.transitpulse.drivertracker.R

/** Staged permission sequence: location -> background location -> notifications ->
 * battery optimization -> device location-services check. Each stage proceeds
 * automatically once satisfied or declined; declining never blocks the flow
 * (a degraded tracking path is acceptable, per the product spec). */
private enum class Step { IDLE, BACKGROUND_EXPLANATION, BATTERY_EXPLANATION, DONE }

class PermissionFlowHandle internal constructor(private val trigger: () -> Unit) {
    fun start() = trigger()
}

@Composable
fun rememberPermissionFlow(onReady: () -> Unit): PermissionFlowHandle {
    val context = LocalContext.current
    val currentOnReady by rememberUpdatedState(onReady)

    var step by remember { mutableStateOf(Step.IDLE) }
    var showPrecisionWarning by remember { mutableStateOf(false) }
    var showNotificationsWarning by remember { mutableStateOf(false) }

    val locationServicesLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.StartIntentSenderForResult(),
    ) { currentOnReady() }

    fun checkLocationServices() {
        val request = LocationRequest.Builder(Priority.PRIORITY_HIGH_ACCURACY, 10_000L).build()
        val settingsRequest = LocationSettingsRequest.Builder().addLocationRequest(request).build()
        LocationServices.getSettingsClient(context)
            .checkLocationSettings(settingsRequest)
            .addOnSuccessListener { currentOnReady() }
            .addOnFailureListener { exception ->
                if (exception is ResolvableApiException) {
                    locationServicesLauncher.launch(IntentSenderRequest.Builder(exception.resolution).build())
                } else {
                    currentOnReady()
                }
            }
    }

    fun proceedToLocationServicesCheck() {
        step = Step.DONE
        checkLocationServices()
    }

    fun proceedToBattery() {
        val pm = context.getSystemService(Context.POWER_SERVICE) as PowerManager
        if (!pm.isIgnoringBatteryOptimizations(context.packageName)) {
            step = Step.BATTERY_EXPLANATION
        } else {
            proceedToLocationServicesCheck()
        }
    }

    val notificationLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission(),
    ) { granted ->
        showNotificationsWarning = !granted
        proceedToBattery()
    }

    fun proceedToNotifications() {
        val needsNotificationPermission = Build.VERSION.SDK_INT >= 33 &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        if (needsNotificationPermission) {
            notificationLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
        } else {
            proceedToBattery()
        }
    }

    val backgroundLocationLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission(),
    ) { proceedToNotifications() }

    val fineCoarseLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestMultiplePermissions(),
    ) { result ->
        val fineGranted = result[Manifest.permission.ACCESS_FINE_LOCATION] == true
        val coarseGranted = result[Manifest.permission.ACCESS_COARSE_LOCATION] == true
        showPrecisionWarning = coarseGranted && !fineGranted

        val needsBackground = fineGranted && Build.VERSION.SDK_INT >= 29 &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_BACKGROUND_LOCATION) != PackageManager.PERMISSION_GRANTED
        if (needsBackground) {
            step = Step.BACKGROUND_EXPLANATION
        } else {
            proceedToNotifications()
        }
    }

    fun start() {
        fineCoarseLauncher.launch(
            arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION),
        )
    }

    if (step == Step.BACKGROUND_EXPLANATION) {
        AlertDialog(
            onDismissRequest = { step = Step.IDLE; proceedToNotifications() },
            title = { Text(stringResource(R.string.permission_background_title)) },
            text = { Text(stringResource(R.string.permission_background_message)) },
            confirmButton = {
                TextButton(onClick = {
                    step = Step.IDLE
                    backgroundLocationLauncher.launch(Manifest.permission.ACCESS_BACKGROUND_LOCATION)
                }) { Text(stringResource(R.string.permission_continue)) }
            },
            dismissButton = {
                TextButton(onClick = { step = Step.IDLE; proceedToNotifications() }) {
                    Text(stringResource(R.string.permission_not_now))
                }
            },
        )
    }

    if (step == Step.BATTERY_EXPLANATION) {
        AlertDialog(
            onDismissRequest = { step = Step.IDLE; proceedToLocationServicesCheck() },
            title = { Text(stringResource(R.string.permission_battery_title)) },
            text = { Text(stringResource(R.string.permission_battery_message)) },
            confirmButton = {
                TextButton(onClick = {
                    step = Step.IDLE
                    val intent = Intent(
                        Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                        Uri.parse("package:${context.packageName}"),
                    )
                    (context as? Activity)?.startActivity(intent)
                    proceedToLocationServicesCheck()
                }) { Text(stringResource(R.string.permission_continue)) }
            },
            dismissButton = {
                TextButton(onClick = { step = Step.IDLE; proceedToLocationServicesCheck() }) {
                    Text(stringResource(R.string.permission_not_now))
                }
            },
        )
    }

    if (showPrecisionWarning) {
        AlertDialog(
            onDismissRequest = { showPrecisionWarning = false },
            title = { Text(stringResource(R.string.permission_location_title)) },
            text = { Text(stringResource(R.string.permission_location_precise_warning)) },
            confirmButton = {
                TextButton(onClick = {
                    showPrecisionWarning = false
                    fineCoarseLauncher.launch(
                        arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION),
                    )
                }) { Text(stringResource(R.string.permission_location_grant_precise)) }
            },
            dismissButton = {
                TextButton(onClick = { showPrecisionWarning = false }) { Text(stringResource(R.string.permission_not_now)) }
            },
        )
    }

    if (showNotificationsWarning) {
        AlertDialog(
            onDismissRequest = { showNotificationsWarning = false },
            title = { Text(stringResource(R.string.permission_notifications_title)) },
            text = { Text(stringResource(R.string.permission_notifications_declined_warning)) },
            confirmButton = {
                TextButton(onClick = { showNotificationsWarning = false }) { Text(stringResource(R.string.action_ok)) }
            },
        )
    }

    return remember { PermissionFlowHandle { start() } }
}
