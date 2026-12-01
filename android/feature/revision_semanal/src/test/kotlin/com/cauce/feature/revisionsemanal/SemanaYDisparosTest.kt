package com.cauce.feature.revisionsemanal

import com.cauce.core.events.Envelope
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.JsonObject
import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SemanaYDisparosTest {
    @Test
    fun `lunes of any day is the Monday on or before`() {
        assertEquals(LocalDate.parse("2026-11-30"), lunes(LocalDate.parse("2026-11-30")))
        assertEquals(LocalDate.parse("2026-11-30"), lunes(LocalDate.parse("2026-12-03")))
        assertEquals(LocalDate.parse("2026-11-30"), lunes(LocalDate.parse("2026-12-06")))
    }

    @Test
    fun `a week with the end of daylight saving lasts 169 hours`() {
        val s = ventana(LocalDate.parse("2026-10-19"), ZoneId.of("Europe/Madrid"))
        assertEquals(Duration.ofHours(169), Duration.between(s.desde, s.hasta))
        assertEquals(Instant.parse("2026-10-18T22:00:00Z"), s.desde)
    }

    @Test
    fun `window is half open`() {
        val s = ventana(LocalDate.parse("2026-11-30"), ZoneId.of("America/La_Paz"))
        assertTrue(s.contiene(s.desde))
        assertFalse(s.contiene(s.hasta))
        assertFalse(s.contiene(s.desde.minusSeconds(1)))
    }

    @Test
    fun `a nonexistent midnight uses the offset before the gap`() {
        // America/Sao_Paulo skipped 2018-11-04 00:00 (clocks went from 23:59 -03 to 01:00 -02).
        val t = medianocheLocal(LocalDate.parse("2018-11-04"), ZoneId.of("America/Sao_Paulo"))
        assertEquals(Instant.parse("2018-11-04T03:00:00Z"), t)
    }

    private fun ev(type: String, ts: String, fields: Map<String, Any>) = Envelope(
        id = "$type-$ts", userId = "u", deviceId = "d", type = type, v = 1, ts = ts,
        payload = JsonObject(fields.mapValues { (_, v) -> if (v is Int) JsonPrimitive(v) else JsonPrimitive(v.toString()) }),
    )

    private fun fired(ts: String) = ev("alarma_disparada", ts, mapOf("alarma_id" to "a", "programada_para" to "p"))
    private fun answered(ts: String, accion: String, n: Int? = null): Envelope {
        val f = mutableMapOf<String, Any>("alarma_id" to "a", "programada_para" to "p", "accion" to accion)
        if (n != null) f["pospuesta_n"] = n
        return ev("alarma_atendida", ts, f)
    }

    @Test
    fun `answer after the last ring gives result and seconds`() {
        val d = emparejarDisparos(listOf(fired("2026-12-01T10:00:00Z"), answered("2026-12-01T10:00:07Z", "hecho"))).single()
        assertEquals("hecho", d.resultado)
        assertEquals(7, d.segundos)
    }

    @Test
    fun `a ring after the last answer leaves it unanswered`() {
        val d = emparejarDisparos(
            listOf(fired("2026-12-01T10:00:00Z"), answered("2026-12-01T10:00:07Z", "pospuesta", 1), fired("2026-12-01T10:05:00Z")),
        ).single()
        assertNull(d.resultado)
        assertEquals(1, d.vecesPospuesta)
        assertEquals(Instant.parse("2026-12-01T10:00:00Z"), d.disparadaAt)
    }

    @Test
    fun `an answer without a ring is dropped and duplicate snooze counts once`() {
        assertTrue(emparejarDisparos(listOf(answered("2026-12-01T10:00:07Z", "hecho"))).isEmpty())
        val d = emparejarDisparos(
            listOf(
                fired("2026-12-01T10:00:00Z"),
                answered("2026-12-01T10:00:03Z", "pospuesta", 1),
                answered("2026-12-01T10:00:04Z", "pospuesta", 1),
            ),
        ).single()
        assertEquals(1, d.vecesPospuesta)
    }

    @Test
    fun `median and attention threshold`() {
        assertNull(mediana(emptyList()))
        assertEquals(7.0, mediana(listOf(9, 7, 3)))
        assertEquals(13.5, mediana(listOf(7, 20)))
        assertTrue(pideAtencion(2, 4))
        assertFalse(pideAtencion(2, 5))
        assertFalse(pideAtencion(1, 1))
    }
}
