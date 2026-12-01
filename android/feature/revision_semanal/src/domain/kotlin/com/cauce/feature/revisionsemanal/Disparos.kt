package com.cauce.feature.revisionsemanal

import com.cauce.core.events.CauceJson
import com.cauce.core.events.Envelope
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.decodeFromJsonElement
import java.time.Duration
import java.time.Instant

@Serializable
internal data class DisparoPayload(
    @SerialName("alarma_id") val alarmaId: String = "",
    @SerialName("programada_para") val programadaPara: String = "",
    val accion: String = "",
    @SerialName("pospuesta_n") val pospuestaN: Int? = null,
)

@Serializable
internal data class EstadoPayload(
    @SerialName("alarma_id") val alarmaId: String = "",
    @SerialName("reunion_id") val reunionId: String = "",
    val titulo: String = "",
    val tipo: String = "",
)

/** One fired occurrence, read like alarmas P4. [resultado] is null while unanswered. */
internal data class Disparo(
    val alarmaId: String,
    val programada: String,
    val disparadaAt: Instant,
    val resultado: String?,
    val segundos: Int,
    val vecesPospuesta: Int,
)

private class Ocurrencia {
    val disparos = mutableListOf<Instant>()
    var ultima: Instant? = null
    var accion: String = ""
    val pospuestasN = mutableSetOf<Int>()
}

/** Pairs `alarma_disparada` and `alarma_atendida` (v1) per occurrence; occurrences never fired are dropped. */
internal fun emparejarDisparos(events: List<Envelope>): List<Disparo> {
    val ocs = linkedMapOf<Pair<String, String>, Ocurrencia>()
    for (ev in events) {
        if (ev.v != 1 || (ev.type != "alarma_disparada" && ev.type != "alarma_atendida")) continue
        val p = CauceJson.wire.decodeFromJsonElement<DisparoPayload>(ev.payload)
        val ts = parseTs(ev.ts)
        val o = ocs.getOrPut(p.alarmaId to p.programadaPara) { Ocurrencia() }
        if (ev.type == "alarma_disparada") {
            o.disparos += ts
            continue
        }
        val ultima = o.ultima
        if (ultima == null || !ts.isBefore(ultima)) {
            o.ultima = ts
            o.accion = p.accion
        }
        if (p.accion == "pospuesta" && p.pospuestaN != null) o.pospuestasN += p.pospuestaN
    }
    return ocs.mapNotNull { (k, o) ->
        if (o.disparos.isEmpty()) return@mapNotNull null
        val first = o.disparos.min()
        val last = o.disparos.max()
        val ultima = o.ultima
        val answered = ultima != null && !last.isAfter(ultima)
        Disparo(
            alarmaId = k.first,
            programada = k.second,
            disparadaAt = first,
            resultado = if (answered) o.accion else null,
            segundos = if (answered) Duration.between(last, ultima).seconds.toInt() else 0,
            vecesPospuesta = o.pospuestasN.size,
        )
    }.sortedWith(compareBy<Disparo>({ it.disparadaAt }, { it.alarmaId }, { it.programada }))
}

internal data class Etiqueta(val titulo: String?, val tipo: String?)

private class Vigente(val titulo: String, val tipo: String, val ts: Instant)

/**
 * Title and type of an `alarma_id`: own alarms from the last `alarma_creada`/`alarma_modificada`
 * (v2, v3) by `ts`; `gcal:<id>` from the last `reunion_sincronizada`, always type `reunion`.
 */
internal fun etiquetas(events: List<Envelope>): (String) -> Etiqueta {
    val alarmas = hashMapOf<String, Vigente>()
    val reuniones = hashMapOf<String, Vigente>()
    for (ev in events) {
        val target = when {
            (ev.type == "alarma_creada" || ev.type == "alarma_modificada") && (ev.v == 2 || ev.v == 3) -> alarmas
            ev.type == "reunion_sincronizada" && ev.v == 1 -> reuniones
            else -> continue
        }
        val p = CauceJson.wire.decodeFromJsonElement<EstadoPayload>(ev.payload)
        val id = if (ev.type == "reunion_sincronizada") p.reunionId else p.alarmaId
        val ts = parseTs(ev.ts)
        val prev = target[id]
        if (prev == null || !ts.isBefore(prev.ts)) target[id] = Vigente(p.titulo, p.tipo, ts)
    }
    return { alarmaId ->
        if (alarmaId.startsWith("gcal:")) {
            Etiqueta(reuniones[alarmaId.removePrefix("gcal:")]?.titulo, "reunion")
        } else {
            alarmas[alarmaId]?.let { Etiqueta(it.titulo, it.tipo) } ?: Etiqueta(null, null)
        }
    }
}

@Serializable
internal data class FilaAlarma(
    @SerialName("alarma_id") val alarmaId: String,
    val titulo: String?,
    val tipo: String?,
    val disparos: Int,
    val hecho: Int,
    val ignoradas: Int,
    @SerialName("mediana_segundos") val medianaSegundos: Double?,
    val atencion: Boolean,
)

@Serializable
internal data class ResumenAlarmas(
    val disparos: Int,
    val hecho: Int,
    val ignoradas: Int,
    @SerialName("sin_respuesta") val sinRespuesta: Int,
    val pospuestas: Int,
    @SerialName("mediana_segundos") val medianaSegundos: Double?,
    @SerialName("por_alarma") val porAlarma: List<FilaAlarma>,
)

private class Conteo {
    var disparos = 0
    var hecho = 0
    var ignoradas = 0
    var sinRespuesta = 0
    var pospuestas = 0
    val segundosHecho = mutableListOf<Int>()

    fun sumar(d: Disparo) {
        disparos++
        when (d.resultado) {
            "hecho" -> {
                hecho++
                segundosHecho += d.segundos
            }
            "ignorada" -> ignoradas++
            else -> sinRespuesta++ // unanswered, or a snooze that never rang again
        }
        if (d.vecesPospuesta >= 1) pospuestas++
    }
}

/** Tallies the occurrences of week [s]. */
internal fun resumirAlarmas(disparos: List<Disparo>, s: Semana, etiquetaDe: (String) -> Etiqueta): ResumenAlarmas {
    val total = Conteo()
    val porAlarma = linkedMapOf<String, Conteo>()
    for (d in disparos) {
        if (!s.contiene(d.disparadaAt)) continue
        total.sumar(d)
        porAlarma.getOrPut(d.alarmaId) { Conteo() }.sumar(d)
    }
    val filas = porAlarma.map { (id, c) ->
        val e = etiquetaDe(id)
        FilaAlarma(
            alarmaId = id, titulo = e.titulo, tipo = e.tipo,
            disparos = c.disparos, hecho = c.hecho, ignoradas = c.ignoradas,
            medianaSegundos = mediana(c.segundosHecho),
            atencion = pideAtencion(c.ignoradas, c.disparos),
        )
    }
    return ResumenAlarmas(
        disparos = total.disparos, hecho = total.hecho, ignoradas = total.ignoradas,
        sinRespuesta = total.sinRespuesta, pospuestas = total.pospuestas,
        medianaSegundos = mediana(total.segundosHecho),
        porAlarma = ordenarPorAlarma(filas),
    )
}

/** Ignored at least twice and at least half of its rings (2.5). */
internal fun pideAtencion(ignoradas: Int, disparos: Int): Boolean = ignoradas >= 2 && 2 * ignoradas >= disparos

/** Median; the mean of the two middle values for an even count; null for none. */
internal fun mediana(xs: List<Int>): Double? {
    if (xs.isEmpty()) return null
    val s = xs.sorted()
    val n = s.size
    return if (n % 2 == 1) s[n / 2].toDouble() else (s[n / 2 - 1] + s[n / 2]) / 2.0
}

/** `atencion` first, then `ignoradas` desc, then `titulo` asc (null last), then `alarma_id`; code point order. */
internal fun ordenarPorAlarma(filas: List<FilaAlarma>): List<FilaAlarma> =
    filas.sortedWith { a, b ->
        when {
            a.atencion != b.atencion -> if (a.atencion) -1 else 1
            a.ignoradas != b.ignoradas -> b.ignoradas.compareTo(a.ignoradas)
            a.titulo != null && b.titulo == null -> -1
            a.titulo == null && b.titulo != null -> 1
            a.titulo != null && a.titulo != b.titulo -> compareCodePoints(a.titulo, b.titulo!!)
            else -> compareCodePoints(a.alarmaId, b.alarmaId)
        }
    }

/** Code point order, unlike String.compareTo (UTF-16 units) for characters outside the BMP. */
internal fun compareCodePoints(a: String, b: String): Int {
    var i = 0
    var j = 0
    while (i < a.length && j < b.length) {
        val ca = a.codePointAt(i)
        val cb = b.codePointAt(j)
        if (ca != cb) return ca.compareTo(cb)
        i += Character.charCount(ca)
        j += Character.charCount(cb)
    }
    return (a.length - i).compareTo(b.length - j)
}
