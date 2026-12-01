package com.controlehoras.app.core.format

import java.time.LocalDate
import java.time.LocalDateTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException
import java.util.Locale
import kotlin.math.abs

val SAO_PAULO: ZoneId = ZoneId.of("America/Sao_Paulo")
private val PT_BR = Locale.forLanguageTag("pt-BR")
private const val EMPTY = "—"
private const val MINUTES_PER_HOUR = 60

private val timeFormat = DateTimeFormatter.ofPattern("HH:mm", PT_BR)
private val dateFormat = DateTimeFormatter.ofPattern("dd/MM/yyyy", PT_BR)
private val weekdayFormat = DateTimeFormatter.ofPattern("EEEE", PT_BR)
private val dayMonthFormat = DateTimeFormatter.ofPattern("d 'de' MMMM", PT_BR)

/** 495 -> "8h15"; null -> "—". Display only: the API owns every calculation. */
fun formatWorkload(minutes: Int?): String =
    minutes?.let { "${it / MINUTES_PER_HOUR}h${(it % MINUTES_PER_HOUR).toString().padStart(2, '0')}" } ?: EMPTY

fun formatSignedDuration(minutes: Int?): String {
    if (minutes == null) return EMPTY
    val sign = if (minutes > 0) "+" else if (minutes < 0) "-" else ""
    return sign + formatWorkload(abs(minutes))
}

/** ISO-8601 instant with an explicit offset -> "HH:mm" in America/Sao_Paulo. */
fun formatTime(instant: String?): String =
    instant?.let { OffsetDateTime.parse(it).atZoneSameInstant(SAO_PAULO).format(timeFormat) } ?: EMPTY

/** Civil date YYYY-MM-DD -> "dd/MM/yyyy". */
fun formatDate(date: String?): String = date?.let { LocalDate.parse(it).format(dateFormat) } ?: EMPTY

/** "2026-01-05" -> "Segunda, 5 de janeiro". */
fun formatDayTitle(date: String): String {
    val day = LocalDate.parse(date)
    val weekday = day.format(weekdayFormat).replace("-feira", "").replaceFirstChar { it.uppercase() }
    return "$weekday, ${day.format(dayMonthFormat)}"
}

/** First and last civil day of the current month in São Paulo, as YYYY-MM-DD. */
fun currentMonthRange(today: LocalDate = LocalDate.now(SAO_PAULO)): Pair<String, String> =
    today.withDayOfMonth(1).toString() to today.withDayOfMonth(today.lengthOfMonth()).toString()

private val localInputFormat = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm", PT_BR)

/** Form text "yyyy-MM-dd HH:mm" (São Paulo wall clock) -> UTC ISO-8601 instant, or null when invalid. */
fun parseLocalInput(value: String): String? = try {
    LocalDateTime.parse(value.trim(), localInputFormat).atZone(SAO_PAULO).toInstant().toString()
} catch (_: DateTimeParseException) {
    null
}

/** ISO-8601 instant -> form text "yyyy-MM-dd HH:mm" in America/Sao_Paulo. */
fun toLocalInput(instant: String): String =
    OffsetDateTime.parse(instant).atZoneSameInstant(SAO_PAULO).format(localInputFormat)
