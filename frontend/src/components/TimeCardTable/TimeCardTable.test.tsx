import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import TimeCardTable from './TimeCardTable'
import type { HistoryDay } from '../../types/api'

const absence: HistoryDay = {
  date: '2026-07-13', firstEntryAt: null, lastExitAt: null, workedMinutes: 0, pausedMinutes: 0,
  balanceMinutes: 0, creditedMinutes: 480, isComplete: true, workLogs: [], holiday: null, workedOnHoliday: false,
}

describe('TimeCardTable', () => {
  it('shows the credited minutes of a justified day', () => {
    render(<TimeCardTable days={[absence]} />)
    expect(screen.getByText('Abonado 8h00')).toBeInTheDocument()
  })

  it('shows nothing extra for a day without credit', () => {
    render(<TimeCardTable days={[{ ...absence, creditedMinutes: 0, balanceMinutes: -480 }]} />)
    expect(screen.queryByText(/Abonado/)).not.toBeInTheDocument()
  })

  it('labels a vacation day without logs as vacation, not as an absence', () => {
    const vacation = {
      holidayId: 'v1', date: '2026-07-13', holidayDate: '2026-07-13', name: 'Férias', scope: 'COMPANY' as const,
      source: 'VACATION' as const, subdivisionCode: null, dayOff: true, kind: 'VACATION' as const, ruleId: null,
      ruleObservedDate: null, ruleBridgeDate: null,
    }
    render(<TimeCardTable days={[{ ...absence, creditedMinutes: 0, holiday: vacation }]} />)
    expect(screen.getByText('Férias')).toBeInTheDocument()
  })
})
