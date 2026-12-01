package com.cauce.feature.alarmas

import com.cauce.core.events.Envelope
import com.cauce.core.events.projection.Projection
import kotlinx.serialization.EncodeDefault
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonPrimitive
import java.time.Duration
import java.time.Instant

@OptIn(ExperimentalSerializationApi::class)
@Serializable
internal data class DisparoHistorial(
    @SerialName("alarma_id") val alarmaId: String,
    @EncodeDefault(EncodeDefault.Mode.ALWAYS) val titulo: String?,
    @SerialName("programada_para") val programadaPara: String,
    @SerialName("disparada_at") val disparadaAt: String,
    @EncodeDefault(EncodeDefault.Mode.ALWAYS) val resultado: String?,
    @EncodeDefault(EncodeDefault.Mode.ALWAYS) @SerialName("atendida_at") val atendidaAt: String?,
    @EncodeDefault(EncodeDefault.Mode.ALWAYS) val segundos: Int?,
    @SerialName("veces_pospuesta") val vecesPospuesta: Int,
)

/** P4 (SPEC §4): one row per fired occurrence, newest first, with what was done and how long it took. */
internal object HistorialDisparos : Projection<List<DisparoHistorial>> {
    override val key: String = "alarmas.historial_disparos"
    override val eventTypes: Set<String> = setOf(
        "alarma_disparada",
        "alarma_atendida",
        "alarma_creada",
        "alarma_modificada",
        "reunion_sincronizada",
    )
    override val serializer: KSerializer<List<DisparoHistorial>> = ListSerializer(DisparoHistorial.serializer())

    private const val DEFAULT_LIMIT = 50

    private class Occurrence(val alarmaId: String, val programada: String) {
        val firings = mutableListOf<Instant>()
        var lastAnswer: Instant? = null
        var accion: String? = null
        val pospuestas = mutableSetOf<Int>()
    }

    override fun compute(events: List<Envelope>, params: JsonObject): List<DisparoHistorial> {
        val desde = params["desde"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotEmpty() }?.let(Instant::parse)
            ?: Instant.parse(params.getValue("now").jsonPrimitive.content).minus(Duration.ofDays(7))
        val filter = params["alarma_id"]?.jsonPrimitive?.contentOrNull
        val limit = params["limit"]?.jsonPrimitive?.content?.trim()?.toInt() ?: DEFAULT_LIMIT
        require(limit >= 1) { "param limit must be at least 1" }

        val titles = foldAlarms(events).associate { it.id to it.titulo }
        val meetingTitles = linkedMapOf<String, Pair<Instant, String>>()
        val occurrences = linkedMapOf<Pair<String, String>, Occurrence>()
        events.forEach { event ->
            when (event.type) {
                "alarma_disparada", "alarma_atendida" -> {
                    if (event.v != 1) return@forEach
                    val alarmaId = event.payload.text("alarma_id")
                    if (filter != null && alarmaId != filter) return@forEach
                    val programada = event.payload.text("programada_para")
                    val ts = Instant.parse(event.ts)
                    val o = occurrences.getOrPut(alarmaId to programada) { Occurrence(alarmaId, programada) }
                    if (event.type == "alarma_disparada") {
                        o.firings += ts
                        return@forEach
                    }
                    val accion = event.payload.text("accion")
                    val last = o.lastAnswer
                    if (last == null || !ts.isBefore(last)) {
                        o.lastAnswer = ts
                        o.accion = accion
                    }
                    if (accion == "pospuesta") {
                        event.payload["pospuesta_n"]?.jsonPrimitive?.intOrNull?.let { o.pospuestas += it }
                    }
                }
                "reunion_sincronizada" -> {
                    if (event.v != 1) return@forEach
                    val id = event.payload.text("reunion_id")
                    val ts = Instant.parse(event.ts)
                    val current = meetingTitles[id]
                    if (current == null || !ts.isBefore(current.first)) {
                        meetingTitles[id] = ts to event.payload.text("titulo")
                    }
                }
            }
        }

        return occurrences.values
            .filter { it.firings.isNotEmpty() }
            .map { o -> o to o.firings.sorted() }
            .filter { (_, firings) -> !firings.first().isBefore(desde) }
            .map { (o, firings) ->
                val first = firings.first()
                val latest = firings.last()
                val answer = o.lastAnswer?.takeIf { !latest.isAfter(it) }
                val titulo = if (o.alarmaId.startsWith("gcal:")) {
                    meetingTitles[o.alarmaId.removePrefix("gcal:")]?.second
                } else {
                    titles[o.alarmaId]
                }
                first to DisparoHistorial(
                    alarmaId = o.alarmaId,
                    titulo = titulo,
                    programadaPara = o.programada,
                    disparadaAt = formatUtc(first),
                    resultado = answer?.let { o.accion },
                    atendidaAt = answer?.let(::formatUtc),
                    segundos = answer?.let { Duration.between(latest, it).seconds.toInt() },
                    vecesPospuesta = o.pospuestas.size,
                )
            }
            .sortedWith(
                compareByDescending<Pair<Instant, DisparoHistorial>> { it.first }
                    .thenBy { it.second.alarmaId }
                    .thenBy { it.second.programadaPara },
            )
            .take(limit)
            .map { it.second }
    }

    private fun JsonObject.text(key: String): String = getValue(key).jsonPrimitive.content
}
