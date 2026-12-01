package com.controlehoras.app.core.format

import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.LocalDate

class FormattersTest {
    @Test
    fun `instants are shown in Sao Paulo time whatever the offset`() {
        assertEquals("09:30", formatTime("2026-01-05T12:30:00Z"))
        assertEquals("09:30", formatTime("2026-01-05T09:30:00-03:00"))
        // Past midnight UTC but still the previous evening in Sao Paulo.
        assertEquals("22:15", formatTime("2026-01-06T01:15:00Z"))
        assertEquals("—", formatTime(null))
    }

    @Test
    fun `civil dates become dd-MM-yyyy without timezone shifting`() {
        assertEquals("05/01/2026", formatDate("2026-01-05"))
        assertEquals("01/03/2026", formatDate("2026-03-01"))
        assertEquals("—", formatDate(null))
    }

    @Test
    fun `day title is pt-BR with capital weekday and no feira suffix`() {
        assertEquals("Segunda, 5 de janeiro", formatDayTitle("2026-01-05"))
        assertEquals("Sábado, 14 de março", formatDayTitle("2026-03-14"))
    }

    @Test
    fun `durations match the Expo formatting`() {
        assertEquals("8h05", formatWorkload(485))
        assertEquals("—", formatWorkload(null))
        assertEquals("+1h30", formatSignedDuration(90))
        assertEquals("-0h15", formatSignedDuration(-15))
        assertEquals("0h00", formatSignedDuration(0))
    }

    @Test
    fun `month range covers the whole month`() {
        assertEquals("2026-02-01" to "2026-02-28", currentMonthRange(LocalDate.parse("2026-02-10")))
    }

    @Test
    fun `form text is Sao Paulo wall clock and round-trips through the UTC instant`() {
        assertEquals("2026-07-13T11:00:00Z", parseLocalInput("2026-07-13 08:00"))
        assertEquals("2026-07-13 08:00", toLocalInput("2026-07-13T11:00:00Z"))
        assertEquals(null, parseLocalInput("13/07/2026 08:00"))
        assertEquals(null, parseLocalInput("2026-07-13 25:00"))
    }
}
