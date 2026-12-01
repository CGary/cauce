package com.cauce.core.sync

import android.content.Context
import android.os.SystemClock
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import java.util.concurrent.TimeUnit

/**
 * When the phone syncs (D23): every 15 minutes, on process start, on the button, a few seconds
 * after a local append ([requestSoon]) and when the app comes to the foreground
 * ([syncOnForeground]).
 */
object SyncScheduler {
    private const val PERIODIC_WORK = "cauce.sync.periodic"
    private const val NOW_WORK = "cauce.sync.now"
    private const val KICK_WORK = "cauce.sync.kick"

    /** Debounce window of [requestSoon]: a burst of appends becomes one sync. */
    private const val SOON_DELAY_SECONDS = 3L

    /** Opening the app more often than this does not sync again. */
    private const val FOREGROUND_MIN_INTERVAL_MS = 60_000L

    private val foregroundThrottle = Throttle(FOREGROUND_MIN_INTERVAL_MS)

    private val networkConstraints = Constraints.Builder()
        .setRequiredNetworkType(NetworkType.CONNECTED)
        .build()

    fun schedule(context: Context) {
        val request = PeriodicWorkRequestBuilder<PushPullWorker>(15, TimeUnit.MINUTES)
            .setConstraints(networkConstraints)
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
            .build()

        WorkManager.getInstance(context)
            .enqueueUniquePeriodicWork(PERIODIC_WORK, ExistingPeriodicWorkPolicy.KEEP, request)
    }

    /**
     * One push/pull as soon as there is network. APPEND_OR_REPLACE never cancels a sync that is
     * running (REPLACE did, which could drop the `onPulled` of events it had already inserted):
     * a request made meanwhile runs right after it, so events appended during a sync are pushed
     * by the next one instead of waiting for the periodic job.
     */
    fun syncNow(context: Context) {
        foregroundThrottle.mark(SystemClock.elapsedRealtime())
        val request = OneTimeWorkRequestBuilder<PushPullWorker>()
            .setConstraints(networkConstraints)
            .build()

        WorkManager.getInstance(context)
            .enqueueUniqueWork(NOW_WORK, ExistingWorkPolicy.APPEND_OR_REPLACE, request)
    }

    /**
     * Debounced [syncNow] after a local append. The request is persisted by WorkManager before
     * this returns (asynchronously, without blocking the caller), so it survives a receiver
     * returning or the process dying. REPLACE on a delayed, tiny [SyncKickWorker] restarts the
     * window on every append; the kick then calls [syncNow], so no running sync is cancelled.
     */
    fun requestSoon(context: Context) {
        val request = OneTimeWorkRequestBuilder<SyncKickWorker>()
            .setInitialDelay(SOON_DELAY_SECONDS, TimeUnit.SECONDS)
            .build()

        WorkManager.getInstance(context)
            .enqueueUniqueWork(KICK_WORK, ExistingWorkPolicy.REPLACE, request)
    }

    /** The activity came to the foreground: sync unless any sync was requested in the last minute. */
    fun syncOnForeground(context: Context) {
        if (foregroundThrottle.wouldAllow(SystemClock.elapsedRealtime())) syncNow(context)
    }
}

/** Fires the debounced request of [SyncScheduler.requestSoon]; does no network itself. */
class SyncKickWorker(appContext: Context, params: WorkerParameters) : CoroutineWorker(appContext, params) {
    override suspend fun doWork(): Result {
        SyncScheduler.syncNow(applicationContext)
        return Result.success()
    }
}

/**
 * Pure rate guard: [wouldAllow] is true when nothing was [mark]ed in the last [minIntervalMs].
 * Time comes in as a monotonic millisecond reading, so it is testable without a clock.
 */
class Throttle(private val minIntervalMs: Long) {
    private var last: Long? = null

    @Synchronized
    fun wouldAllow(nowMs: Long): Boolean {
        val previous = last ?: return true
        return nowMs - previous >= minIntervalMs || nowMs < previous
    }

    @Synchronized
    fun mark(nowMs: Long) {
        last = nowMs
    }
}
