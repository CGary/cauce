package com.cauce.feature.revisionsemanal

import com.cauce.core.events.Envelope
import com.cauce.core.events.projection.Projection
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

@Serializable
internal data class AnteriorResumen(
    val disparos: Int,
    val ignoradas: Int,
    @SerialName("reuniones_cantidad") val reunionesCantidad: Int,
    @SerialName("reuniones_minutos") val reunionesMinutos: Int,
)

@Serializable
internal data class NotaOut(val texto: String, @SerialName("registrada_at") val registradaAt: String)

@Serializable
internal data class NotaAnteriorOut(
    val semana: String,
    val texto: String,
    @SerialName("registrada_at") val registradaAt: String,
)

@Serializable
internal data class ResumenSemanaOut(
    val semana: String,
    val desde: String,
    val hasta: String,
    @SerialName("en_curso") val enCurso: Boolean,
    val alarmas: ResumenAlarmas,
    val reuniones: ResumenReuniones,
    val anterior: AnteriorResumen,
    val nota: NotaOut?,
    @SerialName("nota_anterior") val notaAnterior: NotaAnteriorOut?,
)

/** P1: one week of rings, meetings and reviews (SPEC section 4). */
internal object ResumenSemana : Projection<ResumenSemanaOut> {
    override val key: String = "revision_semanal.resumen_semana"
    override val eventTypes: Set<String> = setOf(
        "alarma_creada",
        "alarma_modificada",
        "alarma_disparada",
        "alarma_atendida",
        "reunion_sincronizada",
        "reunion_eliminada_en_origen",
        "revision_semanal_registrada",
    )
    override val serializer: KSerializer<ResumenSemanaOut> = ResumenSemanaOut.serializer()

    override fun compute(events: List<Envelope>, params: JsonObject): ResumenSemanaOut {
        val now = Instant.parse(params.getValue("now").jsonPrimitive.content)
        val tz = params["tz"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotEmpty() }
            ?: throw IllegalArgumentException("missing required param tz")
        val zone = ZoneId.of(tz)
        val pedida = params["semana"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotEmpty() }
        val l = lunes(if (pedida != null) LocalDate.parse(pedida) else now.atZone(zone).toLocalDate())
        val s = ventana(l, zone)
        val prev = s.anterior(zone)

        val disparos = emparejarDisparos(events)
        val etiquetaDe = etiquetas(events)
        val reuniones = reunionesQueCuentan(events)
        val notas = notasPorSemana(events)

        val alarmasPrev = resumirAlarmas(disparos, prev, etiquetaDe)
        val reunionesPrev = resumirReuniones(reuniones, prev, zone)
        return ResumenSemanaOut(
            semana = s.lunes.toString(),
            desde = formatTs(s.desde),
            hasta = formatTs(s.hasta),
            enCurso = s.contiene(now),
            alarmas = resumirAlarmas(disparos, s, etiquetaDe),
            reuniones = resumirReuniones(reuniones, s, zone),
            anterior = AnteriorResumen(
                disparos = alarmasPrev.disparos,
                ignoradas = alarmasPrev.ignoradas,
                reunionesCantidad = reunionesPrev.cantidad,
                reunionesMinutos = reunionesPrev.minutos,
            ),
            nota = notas[s.lunes.toString()]?.let { NotaOut(it.texto, formatTs(it.ts)) },
            notaAnterior = notas[prev.lunes.toString()]?.let {
                NotaAnteriorOut(prev.lunes.toString(), it.texto, formatTs(it.ts))
            },
        )
    }
}

@Serializable
internal data class RevisionOut(
    val semana: String,
    val nota: String,
    @SerialName("registrada_at") val registradaAt: String,
)

/** P2: the registered reviews, newest week first. */
internal object Revisiones : Projection<List<RevisionOut>> {
    override val key: String = "revision_semanal.revisiones"
    override val eventTypes: Set<String> = setOf("revision_semanal_registrada")
    override val serializer: KSerializer<List<RevisionOut>> = ListSerializer(RevisionOut.serializer())

    private const val DEFAULT_LIMIT = 12

    override fun compute(events: List<Envelope>, params: JsonObject): List<RevisionOut> {
        val limit = params["limit"]?.jsonPrimitive?.content?.trim()?.toInt() ?: DEFAULT_LIMIT
        require(limit >= 1) { "param limit must be at least 1" }
        // YYYY-MM-DD sorts chronologically as text.
        return notasPorSemana(events).entries
            .sortedByDescending { it.key }
            .take(limit)
            .map { (semana, n) -> RevisionOut(semana, n.texto, formatTs(n.ts)) }
    }
}
