package com.cauce.feature.revisionsemanal

import java.time.DayOfWeek
import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.temporal.TemporalAdjusters

/** One local week: [desde, hasta) between two local midnights (SPEC 2.1). */
internal data class Semana(val lunes: LocalDate, val desde: Instant, val hasta: Instant) {
    fun contiene(t: Instant): Boolean = !t.isBefore(desde) && t.isBefore(hasta)

    fun anterior(zone: ZoneId): Semana = ventana(lunes.minusDays(7), zone)
}

/** The Monday on or before [f]. */
internal fun lunes(f: LocalDate): LocalDate = f.with(TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY))

/** The week starting on the civil Monday [lunes]; `hasta` is the next local Monday midnight, not `desde + 168 h`. */
internal fun ventana(lunes: LocalDate, zone: ZoneId): Semana =
    Semana(lunes, medianocheLocal(lunes, zone), medianocheLocal(lunes.plusDays(7), zone))

/**
 * 00:00 local on [f] with the RFC 5545 rule: a nonexistent midnight uses the offset in effect
 * before the gap (java.time would shift it forward), an ambiguous one its first occurrence.
 */
internal fun medianocheLocal(f: LocalDate, zone: ZoneId): Instant {
    val local = f.atTime(LocalTime.MIDNIGHT)
    val rules = zone.rules
    val transition = rules.getTransition(local)
    if (transition != null && transition.isGap) {
        return local.toInstant(transition.offsetBefore)
    }
    return ZonedDateTime.of(local, zone).toInstant()
}
