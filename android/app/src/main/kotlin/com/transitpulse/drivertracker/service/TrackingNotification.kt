package com.transitpulse.drivertracker.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationCompat
import com.transitpulse.drivertracker.MainActivity
import com.transitpulse.drivertracker.R
import com.transitpulse.drivertracker.data.TrackingProblem

private const val CHANNEL_ID = "tracking"
const val TRACKING_NOTIFICATION_ID = 1001

object TrackingNotification {
    fun ensureChannel(context: Context) {
        val manager = context.getSystemService(NotificationManager::class.java) ?: return
        if (manager.getNotificationChannel(CHANNEL_ID) == null) {
            val channel = NotificationChannel(
                CHANNEL_ID,
                context.getString(R.string.notification_channel_name),
                NotificationManager.IMPORTANCE_LOW,
            )
            manager.createNotificationChannel(channel)
        }
    }

    private fun contentIntent(context: Context): PendingIntent {
        val intent = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(
            context, 0, intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    fun buildActive(context: Context, problem: TrackingProblem = TrackingProblem.NONE): Notification {
        ensureChannel(context)
        val statusText = when (problem) {
            TrackingProblem.NONE -> context.getString(R.string.notification_text_active)
            TrackingProblem.NO_NETWORK -> context.getString(R.string.tracking_status_no_network)
            TrackingProblem.NO_GPS -> context.getString(R.string.tracking_status_no_gps)
            TrackingProblem.CLOCK_SKEW -> context.getString(R.string.tracking_status_clock_skew)
            TrackingProblem.AUTH_EXPIRED -> context.getString(R.string.tracking_status_auth_expired)
        }
        return NotificationCompat.Builder(context, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(context.getString(R.string.notification_title_active))
            .setContentText(statusText)
            .setOngoing(true)
            .setContentIntent(contentIntent(context))
            .build()
    }

    fun buildPaused(context: Context): Notification {
        ensureChannel(context)
        return NotificationCompat.Builder(context, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle(context.getString(R.string.notification_title_paused))
            .setContentText(context.getString(R.string.notification_text_paused))
            .setOngoing(true)
            .setContentIntent(contentIntent(context))
            .build()
    }
}
