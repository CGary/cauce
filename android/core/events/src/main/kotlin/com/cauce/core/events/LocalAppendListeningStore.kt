package com.cauce.core.events

/**
 * An [EventStore] that reports every LOCAL append (events produced on this device) to
 * [onLocalAppend] with the appended types, after the insert succeeded (D23).
 *
 * Only [EventStore.append] reports. [EventStore.appendIfAbsent] is the pull path: it already
 * re-applies device effects through the sync's own `onPulled`, so it must not report twice.
 *
 * [onLocalAppend] runs on the appender's thread (a UI coroutine, a receiver's `goAsync` scope),
 * so it must not block: launch work or enqueue it, never wait for it.
 */
class LocalAppendListeningStore(
    private val delegate: EventStore,
    private val onLocalAppend: (Set<String>) -> Unit,
) : EventStore by delegate {
    override suspend fun append(events: List<Envelope>) {
        delegate.append(events)
        if (events.isNotEmpty()) onLocalAppend(events.mapTo(mutableSetOf()) { it.type })
    }
}

/** The features whose [FeatureModule.eventTypes] intersect [types], in registry order. */
fun List<FeatureModule>.touchedBy(types: Set<String>): List<FeatureModule> =
    if (types.isEmpty()) emptyList() else filter { feature -> feature.eventTypes.any { it in types } }
