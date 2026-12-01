import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import UsersPage from './UsersPage'

const useAuthMock = vi.fn()
const useUsersMock = vi.fn()

vi.mock('../../layouts/MainLayout', () => ({ default: ({ children }: { children: ReactNode }) => children }))
vi.mock('../../hooks/useAuth', () => ({ useAuth: () => useAuthMock() }))
vi.mock('../../hooks/useUsers', () => ({ useUsers: () => useUsersMock() }))

const schedule = {
  workStartDate: null, dailyWorkloadMinutes: 470, standardEntryTime: '08:30:00', standardExitTime: '17:20:00',
  lunchEnabled: true, lunchDurationMinutes: 60, workDays: ['MONDAY', 'TUESDAY', 'WEDNESDAY', 'THURSDAY', 'FRIDAY'],
}
const admin = {
  ...schedule, id: 'admin-1', userId: 'admin-1', name: 'Root', email: 'root@example.com', role: 'ADMIN',
  managerId: null, managerName: null, createdById: null, deactivatedAt: null,
}
const employee = {
  ...schedule, id: 'user-1', userId: 'user-1', name: 'Bia', email: 'bia@example.com', role: 'USER',
  managerId: 'admin-1', managerName: 'Root', createdById: 'admin-1', deactivatedAt: null,
}

const createUserMock = vi.fn()
const updateUserMock = vi.fn()
const assignManagerMock = vi.fn()
const setUserActiveMock = vi.fn()

describe('UsersPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useAuthMock.mockReturnValue({ isAdmin: true, user: { userId: 'admin-1' } })
    createUserMock.mockResolvedValue(true)
    updateUserMock.mockResolvedValue(true)
    assignManagerMock.mockResolvedValue(true)
    setUserActiveMock.mockResolvedValue(true)
    useUsersMock.mockReturnValue({
      users: [admin, employee], isLoading: false, isSubmitting: false, error: '', message: '',
      createUser: createUserMock, updateUser: updateUserMock, assignManager: assignManagerMock,
      setUserActive: setUserActiveMock,
    })
  })

  it('lists the team under its manager with the role as plain text', () => {
    render(<UsersPage />)
    expect(screen.getByRole('heading', { level: 1, name: 'Usuários' })).toBeInTheDocument()
    const group = screen.getByRole('article', { name: 'Root' })
    const row = within(group).getByRole('row', { name: /Bia/ })
    expect(within(row).getByText('bia@example.com')).toBeInTheDocument()
    expect(within(row).getByText('Colaborador')).toBeInTheDocument()
  })

  it('reassigns a manager from the table', async () => {
    const user = userEvent.setup()
    render(<UsersPage />)
    await user.selectOptions(screen.getByLabelText('Responsável de Bia'), '')
    expect(assignManagerMock).toHaveBeenCalledWith('user-1', null)
  })

  it('opens the edit form with the user data and saves it', async () => {
    const user = userEvent.setup()
    render(<UsersPage />)
    await user.click(screen.getByRole('button', { name: 'Editar Bia' }))
    const form = screen.getByRole('region', { name: 'Editar usuário' })
    expect(within(form).getByLabelText('Nome')).toHaveValue('Bia')
    await user.click(within(form).getByRole('button', { name: 'Salvar' }))
    expect(updateUserMock).toHaveBeenCalledWith('user-1', expect.objectContaining({ name: 'Bia', role: 'USER' }))
  })

  it('validates the create form before submitting', async () => {
    const user = userEvent.setup()
    render(<UsersPage />)
    await user.click(screen.getByRole('button', { name: 'Criar usuário' }))
    expect(await screen.findByText('Informe o nome.')).toBeInTheDocument()
    expect(createUserMock).not.toHaveBeenCalled()
  })

  it('shows request errors as an alert', () => {
    useUsersMock.mockReturnValue({ ...useUsersMock(), error: 'Falha ao carregar.' })
    render(<UsersPage />)
    expect(screen.getByRole('alert')).toHaveTextContent('Falha ao carregar.')
  })

  it('deactivates a team member after confirmation, but never offers it for the admin own account', async () => {
    const user = userEvent.setup()
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true)
    render(<UsersPage />)
    expect(screen.queryByRole('button', { name: 'Desativar Root' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Desativar Bia' }))
    expect(confirm).toHaveBeenCalled()
    expect(setUserActiveMock).toHaveBeenCalledWith('user-1', false)
    confirm.mockRestore()
  })

  it('does not deactivate when the confirmation is cancelled', async () => {
    const user = userEvent.setup()
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    render(<UsersPage />)
    await user.click(screen.getByRole('button', { name: 'Desativar Bia' }))
    expect(setUserActiveMock).not.toHaveBeenCalled()
    confirm.mockRestore()
  })

  it('moves deactivated accounts to their own list with a reactivate action', async () => {
    const user = userEvent.setup()
    useUsersMock.mockReturnValue({
      ...useUsersMock(),
      users: [admin, { ...employee, deactivatedAt: '2026-07-15T02:30:00.000Z' }],
    })
    render(<UsersPage />)
    const group = screen.getByRole('article', { name: 'Root' })
    expect(within(group).queryByText('Bia')).not.toBeInTheDocument()
    const deactivated = screen.getByRole('region', { name: 'Desativados' })
    expect(within(deactivated).getByText('14/07/2026')).toBeInTheDocument()
    await user.click(within(deactivated).getByRole('button', { name: 'Reativar Bia' }))
    expect(setUserActiveMock).toHaveBeenCalledWith('user-1', true)
  })

  it('hides deactivation from managers', () => {
    useAuthMock.mockReturnValue({ isAdmin: false, user: { userId: 'manager-1' } })
    render(<UsersPage />)
    expect(screen.queryByRole('button', { name: /^Desativar/ })).not.toBeInTheDocument()
  })
})
