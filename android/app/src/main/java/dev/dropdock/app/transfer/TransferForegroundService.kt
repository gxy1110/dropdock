package dev.dropdock.app.transfer

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import dev.dropdock.app.DropDockApplication
import dev.dropdock.app.MainActivity
import dev.dropdock.app.R
import dev.dropdock.app.model.TransferStatus
import dev.dropdock.app.model.TransferTask
import dev.dropdock.app.util.Formatters
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch

/**
 * Keeps large-file uploads alive across backgrounding, screen lock, and Doze
 * via a dataSync Foreground Service with live speed, progress, and Pause/Resume controls.
 */
class TransferForegroundService : Service() {
    private val serviceScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var collectJob: Job? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        ensureChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val engine = (application as DropDockApplication).container.transferEngine
        when (intent?.action) {
            ACTION_PAUSE_ALL -> {
                engine.pauseAll()
                stopSelf()
                return START_NOT_STICKY
            }
            ACTION_STOP -> {
                stopSelf()
                return START_NOT_STICKY
            }
        }

        val initialNotif = buildNotification(engine.tasks.value)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(NOTIFICATION_ID, initialNotif, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } else {
            startForeground(NOTIFICATION_ID, initialNotif)
        }

        if (collectJob == null) {
            collectJob = serviceScope.launch {
                val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
                engine.tasks.collectLatest { list ->
                    if (list.none { it.isActive }) {
                        stopForeground(STOP_FOREGROUND_REMOVE)
                        stopSelf()
                    } else {
                        nm.notify(NOTIFICATION_ID, buildNotification(list))
                    }
                }
            }
        }

        return START_STICKY
    }

    override fun onDestroy() {
        collectJob?.cancel()
        serviceScope.cancel()
        super.onDestroy()
    }

    private fun ensureChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
            val channel = NotificationChannel(
                CHANNEL_ID,
                getString(R.string.notif_channel_name),
                NotificationManager.IMPORTANCE_LOW,
            ).apply {
                description = getString(R.string.notif_channel_desc)
                setShowBadge(false)
            }
            nm.createNotificationChannel(channel)
        }
    }

    private fun buildNotification(tasks: List<TransferTask>): Notification {
        val active = tasks.filter { it.isActive }
        val totalBytes = active.sumOf { it.fileSize }.coerceAtLeast(1L)
        val uploadedBytes = active.sumOf { it.uploadedBytes }.coerceIn(0L, totalBytes)
        val progressPct = ((uploadedBytes * 100L) / totalBytes).toInt().coerceIn(0, 100)
        val totalSpeed = active.filter { it.status == TransferStatus.UPLOADING }.sumOf { it.speedBps }
        val channelLabel = active.firstOrNull { it.channel.isNotEmpty() }?.channel?.uppercase().orEmpty()

        val title = when {
            active.isEmpty() -> "DropDock 传输就绪"
            active.all { it.status == TransferStatus.WAITING_WIFI } -> "等待 Wi-Fi 恢复上传 (${active.size} 项)"
            active.all { it.status == TransferStatus.WAITING_NETWORK } -> "网络中断，恢复后自动续传 (${active.size} 项)"
            else -> buildString {
                append("正在上传 ${active.size} 个文件")
                if (channelLabel.isNotEmpty()) append(" · $channelLabel")
            }
        }

        val text = "${Formatters.speed(totalSpeed)} · ${Formatters.bytes(uploadedBytes)} / ${Formatters.bytes(totalBytes)} ($progressPct%)"

        val openIntent = PendingIntent.getActivity(
            this,
            0,
            Intent(this, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
            },
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val pauseIntent = PendingIntent.getService(
            this,
            1,
            Intent(this, TransferForegroundService::class.java).apply { action = ACTION_PAUSE_ALL },
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_sys_upload)
            .setContentTitle(title)
            .setContentText(text)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setProgress(100, progressPct, active.all { it.status == TransferStatus.HASHING })
            .setContentIntent(openIntent)
            .addAction(android.R.drawable.ic_media_pause, "全部暂停", pauseIntent)
            .build()
    }

    companion object {
        const val CHANNEL_ID = "dropdock_transfer_channel"
        const val NOTIFICATION_ID = 1042
        const val ACTION_START_OR_UPDATE = "dev.dropdock.app.ACTION_START_TRANSFER"
        const val ACTION_PAUSE_ALL = "dev.dropdock.app.ACTION_PAUSE_ALL"
        const val ACTION_STOP = "dev.dropdock.app.ACTION_STOP_TRANSFER"
    }
}
