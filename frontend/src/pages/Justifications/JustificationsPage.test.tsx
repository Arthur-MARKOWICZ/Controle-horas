import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../../contexts/ThemeContext'
import JustificationsPage from './JustificationsPage'
import type { Justification } from '../../types/api'

const useAuthMock = vi.fn()
const useJustificationsMock = vi.fn()

vi.mock('../../hooks/useAuth', () => ({ useAuth: () => useAuthMock() }))
vi.mock('../../hooks/useJustifications', () => ({ useJustifications: (canDecide: boolean) => useJustificationsMock(canDecide) }))

const item = (overrides: Partial<Justification> = {}): Justification => ({
  id: 'j1', userId: 'u1', userName: 'Ana', date: '2026-07-13', text: 'Consulta médica', requestedMinutes: 120,
  approvedMinutes: null, status: 'PENDING', decidedById: null, decidedAt: null, decisionNote: null,
  createdAt: '2026-07-14T12:00:00.000Z', ...overrides,
})

function state(overrides: Record<string, unknown> = {}) {
  return {
    own: [], pending: [], isLoading: false, isSubmitting: false, error: '', message: '',
    create: vi.fn().mockResolvedValue(true), approve: vi.fn().mockResolvedValue(true), reject: vi.fn().mockResolvedValue(true),
    ...overrides,
  }
}

function renderPage() {
  return render(<MemoryRouter><ThemeProvider><JustificationsPage /></ThemeProvider></MemoryRouter>)
}

describe('JustificationsPage', () => {
  beforeEach(() => {
    useAuthMock.mockReturnValue({ user: { name: 'Ana' }, logout: vi.fn(), canManageUsers: false, isAdmin: false })
  })

  it('submits a new justification with the requested minutes', async () => {
    const hook = state()
    useJustificationsMock.mockReturnValue(hook)
    renderPage()
    await userEvent.type(screen.getByLabelText('Data'), '2026-07-13')
    await userEvent.type(screen.getByLabelText('Minutos a abonar'), '120')
    await userEvent.type(screen.getByLabelText('Motivo'), '  Consulta  ')
    await userEvent.click(screen.getByRole('button', { name: 'Enviar justificativa' }))
    await waitFor(() => expect(hook.create).toHaveBeenCalledWith({ date: '2026-07-13', text: 'Consulta', requestedMinutes: 120 }))
  })

  it('requires the reason before submitting', async () => {
    const hook = state()
    useJustificationsMock.mockReturnValue(hook)
    renderPage()
    await userEvent.click(screen.getByRole('button', { name: 'Enviar justificativa' }))
    expect(await screen.findByText('Informe o motivo.')).toBeInTheDocument()
    expect(hook.create).not.toHaveBeenCalled()
  })

  it('lists the own justifications with their status and approved minutes', () => {
    useJustificationsMock.mockReturnValue(state({
      own: [item({ status: 'APPROVED', approvedMinutes: 90 }), item({ id: 'j2', status: 'REJECTED', decisionNote: 'sem atestado' })],
    }))
    renderPage()
    expect(screen.getByText('Aprovada')).toBeInTheDocument()
    expect(screen.getByText('1h30')).toBeInTheDocument()
    expect(screen.getByText('Rejeitada')).toBeInTheDocument()
    expect(screen.getByText(/sem atestado/)).toBeInTheDocument()
  })

  it('hides the team queue from employees', () => {
    useJustificationsMock.mockReturnValue(state({ pending: [item()] }))
    renderPage()
    expect(screen.queryByText('Pendentes da equipe')).not.toBeInTheDocument()
    expect(useJustificationsMock).toHaveBeenCalledWith(false)
  })

  it('lets a manager adjust the minutes before approving and reject without them', async () => {
    useAuthMock.mockReturnValue({ user: { name: 'Gestor' }, logout: vi.fn(), canManageUsers: true, isAdmin: false })
    const hook = state({ pending: [item()] })
    useJustificationsMock.mockReturnValue(hook)
    renderPage()
    const minutes = screen.getByLabelText('Minutos a abonar', { selector: '#approved-j1' })
    expect(minutes).toHaveValue(120)
    await userEvent.clear(minutes)
    await userEvent.type(minutes, '90')
    await userEvent.click(screen.getByRole('button', { name: 'Aprovar' }))
    expect(hook.approve).toHaveBeenCalledWith('j1', 90)
    await userEvent.click(screen.getByRole('button', { name: 'Rejeitar' }))
    expect(hook.reject).toHaveBeenCalledWith('j1')
  })
})
