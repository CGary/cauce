package com.cauce.core.events

import androidx.navigation.NavController
import androidx.navigation.NavGraphBuilder
import com.cauce.core.events.projection.Projection
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonObject
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class LocalAppendListeningStoreTest {
    @Test
    fun `a local append reports the appended types once, after the insert`() = runBlocking {
        val delegate = FakeStore()
        val calls = mutableListOf<Set<String>>()
        val store = LocalAppendListeningStore(delegate) { types ->
            assertEquals(3, delegate.rows.size, "listener runs after the insert")
            calls += types
        }

        store.append(listOf(event("a", "alarma_creada"), event("b", "alarma_disparada"), event("c", "alarma_creada")))

        assertEquals(listOf(setOf("alarma_creada", "alarma_disparada")), calls)
    }

    @Test
    fun `a pull insert does not report`() = runBlocking {
        val calls = mutableListOf<Set<String>>()
        val store = LocalAppendListeningStore(FakeStore()) { calls += it }

        val inserted = store.appendIfAbsent(listOf(event("a", "alarma_creada")))
        store.markSynced(listOf("a"))

        assertEquals(1, inserted)
        assertTrue(calls.isEmpty())
    }

    @Test
    fun `an empty or failed append does not report`() = runBlocking {
        val calls = mutableListOf<Set<String>>()
        val store = LocalAppendListeningStore(FakeStore(failOnAppend = true)) { calls += it }

        store.append(emptyList())
        assertFailsWith<InvalidEventException> { store.append(listOf(event("a", "alarma_creada"))) }

        assertTrue(calls.isEmpty())
    }

    @Test
    fun `touchedBy keeps only the features whose types intersect`() {
        val alarmas = FakeFeature("alarmas", setOf("alarma_creada", "reunion_sincronizada"))
        val calendario = FakeFeature("calendario_google", setOf("reunion_sincronizada"))
        val features = listOf(alarmas, calendario)

        assertEquals(listOf(alarmas, calendario), features.touchedBy(setOf("reunion_sincronizada")))
        assertEquals(listOf(alarmas), features.touchedBy(setOf("alarma_creada", "otro")))
        assertEquals(emptyList(), features.touchedBy(setOf("otro")))
        assertEquals(emptyList(), features.touchedBy(emptySet()))
    }

    private class FakeFeature(override val id: String, override val eventTypes: Set<String>) : FeatureModule {
        override val projections: List<Projection<*>> = emptyList()

        override fun NavGraphBuilder.navGraph(nav: NavController) = Unit
    }

    private class FakeStore(private val failOnAppend: Boolean = false) : EventStore {
        val rows = mutableListOf<Envelope>()

        override fun observeAll(): Flow<List<Envelope>> = flowOf(rows.toList())

        override fun observeByTypes(types: Set<String>): Flow<List<Envelope>> =
            flowOf(rows.filter { it.type in types })

        override suspend fun append(events: List<Envelope>) {
            if (failOnAppend && events.isNotEmpty()) throw InvalidEventException(events.first().id, listOf("bad"))
            rows += events
        }

        override suspend fun appendIfAbsent(events: List<Envelope>): Int {
            val known = rows.mapTo(mutableSetOf()) { it.id }
            val fresh = events.filter { known.add(it.id) }
            rows += fresh
            return fresh.size
        }

        override suspend fun pending(): List<Envelope> = emptyList()

        override suspend fun markSynced(ids: Collection<String>) = Unit
    }

    private fun event(id: String, type: String): Envelope = Envelope(
        id = id,
        userId = "u1",
        deviceId = "test",
        type = type,
        v = 1,
        ts = "2026-10-22T10:00:00Z",
        payload = JsonObject(emptyMap()),
    )
}
