package com.cauce.feature.revisionsemanal

import com.cauce.core.events.CauceJson
import com.cauce.core.events.Envelope
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.decodeFromJsonElement
import java.time.Instant
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter

@Serializable
internal data class RevisionRegistrada(val semana: String, val nota: String)

/** The vigente review of one week. */
internal data class Nota(val texto: String, val ts: Instant)

private val UTC_FORMAT: DateTimeFormatter =
    DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ss'Z'").withZone(ZoneOffset.UTC)

internal fun parseTs(s: String): Instant = OffsetDateTime.parse(s).toInstant()

internal fun formatTs(t: Instant): String = UTC_FORMAT.format(t)

/**
 * Last `revision_semanal_registrada` v1 by `ts` per week (ties: later in the input), keyed by the
 * Monday of `payload.semana` as `YYYY-MM-DD` (any day is normalised to its Monday).
 */
internal fun notasPorSemana(events: List<Envelope>): Map<String, Nota> {
    val out = linkedMapOf<String, Nota>()
    for (ev in events) {
        if (ev.type != "revision_semanal_registrada" || ev.v != 1) continue
        val p = CauceJson.wire.decodeFromJsonElement<RevisionRegistrada>(ev.payload)
        val key = lunes(LocalDate.parse(p.semana)).toString()
        val ts = parseTs(ev.ts)
        val prev = out[key]
        if (prev != null && ts.isBefore(prev.ts)) continue
        out[key] = Nota(p.nota, ts)
    }
    return out
}
