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
})
