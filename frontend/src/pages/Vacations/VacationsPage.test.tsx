import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../../contexts/ThemeContext'
import VacationsPage from './VacationsPage'
import type { Vacation } from '../../types/api'

const useAuthMock = vi.fn()
const useVacationsMock = vi.fn()

vi.mock('../../hooks/useAuth', () => ({ useAuth: () => useAuthMock() }))
vi.mock('../../hooks/useVacations', () => ({ useVacations: (canDecide: boolean) => useVacationsMock(canDecide) }))

const item = (overrides: Partial<Vacation> = {}): Vacation => ({
  id: 'v1', userId: 'u1', userName: 'Ana', startDate: '2999-08-10', endDate: '2999-08-14', note: 'Viagem',
  status: 'PENDING', decidedById: null, decidedAt: null, decisionNote: null, createdAt: '2026-07-14T12:00:00.000Z', ...overrides,
})

function state(overrides: Record<string, unknown> = {}) {
  return {
    own: [], pending: [], isLoading: false, isSubmitting: false, error: '', message: '',
    create: vi.fn().mockResolvedValue(true), approve: vi.fn().mockResolvedValue(true),
    reject: vi.fn().mockResolvedValue(true), cancel: vi.fn().mockResolvedValue(true),
    ...overrides,
  }
}

function renderPage() {
  return render(<MemoryRouter><ThemeProvider><VacationsPage /></ThemeProvider></MemoryRouter>)
}

describe('VacationsPage', () => {
  beforeEach(() => {
    useAuthMock.mockReturnValue({ user: { name: 'Ana' }, logout: vi.fn(), canManageUsers: false, isAdmin: false })
  })

  it('submits a vacation request with the optional note trimmed', async () => {
    const hook = state()
    useVacationsMock.mockReturnValue(hook)
    renderPage()
    await userEvent.type(screen.getByLabelText('Início'), '2999-08-10')
    await userEvent.type(screen.getByLabelText('Fim'), '2999-08-14')
    await userEvent.type(screen.getByLabelText('Observação (opcional)'), '  Viagem  ')
    await userEvent.click(screen.getByRole('button', { name: 'Solicitar férias' }))
    await waitFor(() => expect(hook.create).toHaveBeenCalledWith({ startDate: '2999-08-10', endDate: '2999-08-14', note: 'Viagem' }))
  })

  it('omits an empty note and blocks an end date before the start', async () => {
    const hook = state()
    useVacationsMock.mockReturnValue(hook)
    renderPage()
    await userEvent.type(screen.getByLabelText('Início'), '2999-08-14')
    await userEvent.type(screen.getByLabelText('Fim'), '2999-08-10')
    await userEvent.click(screen.getByRole('button', { name: 'Solicitar férias' }))
    expect(await screen.findByText('A data final não pode ser anterior ao início.')).toBeInTheDocument()
    expect(hook.create).not.toHaveBeenCalled()
    await userEvent.clear(screen.getByLabelText('Fim'))
    await userEvent.type(screen.getByLabelText('Fim'), '2999-08-20')
    await userEvent.click(screen.getByRole('button', { name: 'Solicitar férias' }))
    await waitFor(() => expect(hook.create).toHaveBeenCalledWith({ startDate: '2999-08-14', endDate: '2999-08-20' }))
  })

  it('lists the own vacations and only offers cancel before the start', async () => {
    const hook = state({
      own: [
        item({ id: 'future', status: 'APPROVED' }),
        item({ id: 'started', startDate: '2000-01-10', endDate: '2000-01-20', status: 'APPROVED' }),
        item({ id: 'rejected', status: 'REJECTED', decisionNote: 'equipe reduzida' }),
      ],
    })
    useVacationsMock.mockReturnValue(hook)
    renderPage()
    expect(screen.getAllByText('Aprovada')).toHaveLength(2)
    expect(screen.getByText('Rejeitada')).toBeInTheDocument()
    expect(screen.getByText(/equipe reduzida/)).toBeInTheDocument()
    const cancels = screen.getAllByRole('button', { name: 'Cancelar' })
    expect(cancels).toHaveLength(1)
    await userEvent.click(cancels[0])
    expect(hook.cancel).toHaveBeenCalledWith('future')
  })

  it('hides the team queue from employees', () => {
    useVacationsMock.mockReturnValue(state({ pending: [item()] }))
    renderPage()
    expect(screen.queryByText('Pendentes da equipe')).not.toBeInTheDocument()
    expect(useVacationsMock).toHaveBeenCalledWith(false)
  })

  it('lets a manager approve and reject a pending request', async () => {
    useAuthMock.mockReturnValue({ user: { name: 'Gestor' }, logout: vi.fn(), canManageUsers: true, isAdmin: false })
    const hook = state({ pending: [item()] })
    useVacationsMock.mockReturnValue(hook)
    renderPage()
    expect(screen.getByText('Ana')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Aprovar' }))
    expect(hook.approve).toHaveBeenCalledWith('v1')
    await userEvent.click(screen.getByRole('button', { name: 'Rejeitar' }))
    expect(hook.reject).toHaveBeenCalledWith('v1')
  })
})
