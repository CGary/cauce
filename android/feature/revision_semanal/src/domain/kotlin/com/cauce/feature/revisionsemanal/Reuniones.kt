package com.cauce.feature.revisionsemanal

import com.cauce.core.events.CauceJson
import com.cauce.core.events.Envelope
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.decodeFromJsonElement
import java.time.Duration
import java.time.Instant
import java.time.ZoneId

@Serializable
internal data class ReunionPayload(
    @SerialName("reunion_id") val reunionId: String,
    val cuenta: String = "",
    val calendario: String? = null,
    val inicio: String = "",
    val fin: String = "",
    @SerialName("todo_el_dia") val todoElDia: Boolean = false,
    val estado: String = "",
    val respuesta: String = "",
)

/** A meeting that counts (SPEC section 4, "Reuniones"). */
internal data class Reunion(val id: String, val inicio: Instant, val fin: Instant) {
    /** Whole minutes, truncated; 0 when `fin <= inicio`. */
    fun minutos(): Int = if (!fin.isAfter(inicio)) 0 else Duration.between(inicio, fin).toMinutes().toInt()
}

private class Estado(val ts: Instant, val reunion: Reunion?)

/**
 * Folds `reunion_sincronizada` and `reunion_eliminada_en_origen` (v1) to the last state per
 * `reunion_id` by `ts` (ties: later in the input) and keeps those that count, whatever their date.
 */
internal fun reunionesQueCuentan(events: List<Envelope>): List<Reunion> {
    val estados = linkedMapOf<String, Estado>()
    for (ev in events) {
        if (ev.v != 1 || (ev.type != "reunion_sincronizada" && ev.type != "reunion_eliminada_en_origen")) continue
        val p = CauceJson.wire.decodeFromJsonElement<ReunionPayload>(ev.payload)
        val ts = parseTs(ev.ts)
        val prev = estados[p.reunionId]
        if (prev != null && ts.isBefore(prev.ts)) continue
        if (ev.type == "reunion_eliminada_en_origen") {
            estados[p.reunionId] = Estado(ts, null)
            continue
        }
        val propio = p.calendario == null || p.calendario == p.cuenta
        val cuenta = propio && !p.todoElDia && p.estado == "confirmada" && p.respuesta != "rechazada"
        estados[p.reunionId] = Estado(
            ts,
            if (cuenta) Reunion(p.reunionId, parseTs(p.inicio), parseTs(p.fin)) else null,
        )
    }
    return estados.values.mapNotNull { it.reunion }
        .sortedWith(compareBy<Reunion>({ it.inicio }, { it.id }))
}

@Serializable
internal data class DiaResumen(val fecha: String, val cantidad: Int, val minutos: Int)

@Serializable
internal data class ResumenReuniones(
    val cantidad: Int,
    val minutos: Int,
    val solapes: Int,
    @SerialName("por_dia") val porDia: List<DiaResumen>,
)

/** Tallies the meetings that start in week [s], by the local day of their start. */
internal fun resumirReuniones(rs: List<Reunion>, s: Semana, zone: ZoneId): ResumenReuniones {
    val cantidades = IntArray(7)
    val minutos = IntArray(7)
    val deLaSemana = rs.filter { s.contiene(it.inicio) }
    for (r in deLaSemana) {
        val i = (r.inicio.atZone(zone).toLocalDate().toEpochDay() - s.lunes.toEpochDay()).toInt()
        if (i in 0..6) {
            cantidades[i]++
            minutos[i] += r.minutos()
        }
    }
    return ResumenReuniones(
        cantidad = deLaSemana.size,
        minutos = deLaSemana.sumOf { it.minutos() },
        solapes = contarSolapes(deLaSemana),
        porDia = (0..6).map { DiaResumen(s.lunes.plusDays(it.toLong()).toString(), cantidades[it], minutos[it]) },
    )
}

/** Distinct pairs with `a.inicio < b.fin` and `b.inicio < a.fin`; back-to-back meetings do not overlap. */
internal fun contarSolapes(rs: List<Reunion>): Int {
    var n = 0
    for (i in rs.indices) for (j in i + 1 until rs.size) {
        if (rs[i].inicio.isBefore(rs[j].fin) && rs[j].inicio.isBefore(rs[i].fin)) n++
    }
    return n
}
