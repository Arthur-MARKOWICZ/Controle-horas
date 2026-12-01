import { describe, expect, it } from 'vitest'
import {
  formatSignedDuration,
  formatInstantTime,
  formatWorkload,
  getCurrentMonthRange,
  getCurrentWeekRange,
  formatInstantDate,
} from './formatTime'

describe('formatTime', () => {
  it('formats workload and signed durations', () => {
    expect(formatWorkload(530)).toBe('8h50')
    expect(formatSignedDuration(30)).toBe('+0h30')
    expect(formatSignedDuration(-30)).toBe('-0h30')
    expect(formatSignedDuration(0)).toBe('0h00')
  })

  it('returns the current month range', () => {
    expect(getCurrentMonthRange(new Date('2026-07-14T12:00:00'))).toEqual({
      startDate: '2026-07-01',
      endDate: '2026-07-31',
    })
  })

  it('returns the current week from monday to sunday', () => {
    expect(getCurrentWeekRange(new Date('2026-07-15T12:00:00'))).toEqual({ startDate: '2026-07-13', endDate: '2026-07-19' })
    expect(getCurrentWeekRange(new Date('2026-07-19T12:00:00'))).toEqual({ startDate: '2026-07-13', endDate: '2026-07-19' })
  })

  it('formats an instant as a Sao Paulo calendar date', () => {
    expect(formatInstantDate('2026-07-15T02:30:00.000Z')).toBe('14/07/2026')
    expect(formatInstantDate(null)).toBe('—')
  })

  it('formats imported instants in the Sao Paulo timezone', () => {
    expect(formatInstantTime('2026-07-14T16:00:00.000Z')).toBe('13:00')
  })
})
