import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../../contexts/ThemeContext'
import ScheduleSettingsPage from './ScheduleSettingsPage'

const useAuthMock = vi.fn()
const useDashboardMock = vi.fn()

vi.mock('../../hooks/useAuth', () => ({
  useAuth: () => useAuthMock(),
}))

vi.mock('../../hooks/useDashboard', () => ({
  useDashboard: () => useDashboardMock(),
}))

function renderPage() {
  return render(
    <MemoryRouter>
      <ThemeProvider>
        <ScheduleSettingsPage />
      </ThemeProvider>
    </MemoryRouter>,
  )
}

describe('ScheduleSettingsPage', () => {
  const saveDailyWorkload = vi.fn()

  beforeEach(() => {
    saveDailyWorkload.mockReset()
    useAuthMock.mockReturnValue({ user: { name: 'Arthur' }, logout: vi.fn(), canManageUsers: false })
    useDashboardMock.mockReturnValue({
      isLoading: false,
      isSubmitting: false,
      error: '',
      message: '',
      saveDailyWorkload,
      dashboard: {
        dailyWorkloadMinutes: 470,
        standardEntryTime: '08:30:00',
        standardExitTime: '17:20:00',
        lunchEnabled: true,
        lunchDurationMinutes: 60,
        workDays: ['MONDAY', 'TUESDAY', 'WEDNESDAY', 'THURSDAY', 'FRIDAY'],
        workStartDate: '2026-01-05',
      },
    })
  })

  it('renders the schedule form with saved values and work day chips', async () => {
    renderPage()

    expect(screen.getByRole('heading', { level: 1, name: 'Jornada' })).toBeInTheDocument()
    await waitFor(() => expect(screen.getByLabelText('Entrada padrão')).toHaveValue('08:30'))
    expect(screen.getByLabelText('Saída padrão')).toHaveValue('17:20')
    expect(screen.getByRole('checkbox', { name: 'Segunda' })).toBeChecked()
    expect(screen.getByRole('checkbox', { name: 'Domingo' })).not.toBeChecked()
    expect(screen.queryByText('Voltar ao Dashboard')).not.toBeInTheDocument()
  })

  it('saves the schedule with the selected work days', async () => {
    renderPage()
    await waitFor(() => expect(screen.getByLabelText('Entrada padrão')).toHaveValue('08:30'))

    fireEvent.click(screen.getByRole('checkbox', { name: 'Sábado' }))
    fireEvent.click(screen.getByRole('button', { name: 'Salvar jornada' }))

    await waitFor(() => expect(saveDailyWorkload).toHaveBeenCalledWith({
      standardEntryTime: '08:30',
      standardExitTime: '17:20',
      lunchEnabled: true,
      lunchDurationMinutes: 60,
      workDays: ['MONDAY', 'TUESDAY', 'WEDNESDAY', 'THURSDAY', 'FRIDAY', 'SATURDAY'],
      workStartDate: '2026-01-05',
    }))
  })

  it('requires at least one work day', async () => {
    useDashboardMock.mockReturnValue({
      ...useDashboardMock(),
      dashboard: { ...useDashboardMock().dashboard, workDays: ['MONDAY'] },
    })
    renderPage()
    await waitFor(() => expect(screen.getByLabelText('Entrada padrão')).toHaveValue('08:30'))

    fireEvent.click(screen.getByRole('checkbox', { name: 'Segunda' }))
    fireEvent.click(screen.getByRole('button', { name: 'Salvar jornada' }))

    expect(await screen.findByText('Selecione pelo menos um dia de trabalho.')).toBeInTheDocument()
    expect(saveDailyWorkload).not.toHaveBeenCalled()
  })
})
