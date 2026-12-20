package dev.dropdock.app.util

import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlin.math.ceil
import kotlin.math.ln
import kotlin.math.pow

object Formatters {
    fun bytes(size: Long): String {
        if (size <= 0L) return "0 B"
        val units = arrayOf("B", "KB", "MB", "GB", "TB")
        val exp = (ln(size.toDouble()) / ln(1024.0)).toInt().coerceIn(0, units.lastIndex)
        val value = size / 1024.0.pow(exp.toDouble())
        return when {
            exp == 0 || value >= 100 -> String.format(Locale.US, "%.0f %s", value, units[exp])
            value >= 10 -> String.format(Locale.US, "%.1f %s", value, units[exp])
            else -> String.format(Locale.US, "%.2f %s", value, units[exp])
        }
    }

    fun speed(bps: Double): String {
        if (!bps.isFinite() || bps <= 0.0) return "0 B/s"
        return "${bytes(bps.toLong())}/s"
    }

    fun eta(seconds: Double): String {
        if (!seconds.isFinite() || seconds <= 0.0 || seconds > 86400 * 7) return "--"
        val s = ceil(seconds).toLong()
        if (s < 60) return "${s}秒"
        val m = s / 60
        val remS = s % 60
        if (m < 60) return "${m}分${remS}秒"
        val h = m / 60
        val remM = m % 60
        return "${h}时${remM}分"
    }

    fun timestamp(unixSec: Long): String {
        if (unixSec <= 0L) return "--"
        val fmt = SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.getDefault())
        return fmt.format(Date(unixSec * 1000L))
    }
}
