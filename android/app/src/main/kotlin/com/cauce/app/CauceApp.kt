package com.cauce.app

import android.app.Application
import android.content.Context
import android.util.Log
import com.cauce.core.events.CauceServices
import com.cauce.core.events.EventStore
import com.cauce.core.events.projection.ProjectionRegistry
import com.cauce.core.events.touchedBy
import com.cauce.core.sync.SyncRuntime
import com.cauce.core.sync.SyncScheduler

/**
 * The app's manual wiring. It is also the [CauceServices] every feature reaches through
 * `context.cauceServices()`; there is no DI framework.
 */
class CauceApp : Application(), CauceServices {
    lateinit var container: AppContainer
        private set

    override val eventStore: EventStore get() = container.eventStore

    override val projections: ProjectionRegistry get() = container.projections

    override fun onCreate() {
        super.onCreate()

        container = AppContainer(
            context = this,
            // A local append re-applies device effects now and asks for a sync in a few
            // seconds (D23). Both only launch or enqueue work, so the appender is not blocked.
            onLocalAppend = { types ->
                applyDeviceEffects(this, types)
                SyncScheduler.requestSoon(this)
            },
        )

        SyncRuntime.configure(
            engine = container.syncEngine,
            uploader = container.blobUploader,
            onPulled = ::applyDeviceEffects,
        )

        SyncScheduler.schedule(this)
        FeatureRegistry.features.forEach { feature -> feature.onAppStart(this) }
        SyncScheduler.syncNow(this)
    }

    /**
     * Device-side effects are re-applied only for features touched by the new events, whether a
     * pull brought them or this device wrote them (AGENTS.md hard rule, D23). One feature failing
     * does not skip the others nor fail the append that triggered it.
     */
    private fun applyDeviceEffects(ctx: Context, types: Set<String>) {
        FeatureRegistry.features.touchedBy(types).forEach { feature ->
            try {
                feature.onEventsPulled(ctx, types)
            } catch (e: Exception) {
                Log.e("CauceApp", "device effects of ${feature.id} failed", e)
            }
        }
    }
}
