import { Alert } from 'react-native'
import { fireEvent, render, screen, waitFor } from '@testing-library/react-native'
import * as userService from '../services/userService'
import UsersScreen from './UsersScreen'

const mockAuth = { isAdmin: true, user: { userId: 'admin-1', role: 'ADMIN' } }
jest.mock('../contexts/AuthContext', () => ({ useAuth: () => mockAuth }))
jest.mock('../contexts/ThemeContext', () => ({ useTheme: () => ({ theme: require('../styles/theme').lightTheme, themeName: 'light', setTheme: jest.fn() }) }))
jest.mock('@react-navigation/native', () => {
  const { useEffect } = require('react')
  return { useFocusEffect: (callback) => useEffect(callback, [callback]) }
})
jest.mock('../services/userService', () => ({
  listUsers: jest.fn(), createUser: jest.fn(), updateUser: jest.fn(), assignManager: jest.fn(),
  deactivateUser: jest.fn(), reactivateUser: jest.fn(),
}))

const schedule = { dailyWorkloadMinutes: 480, standardEntryTime: '08:00:00', standardExitTime: '17:00:00', lunchEnabled: true, lunchDurationMinutes: 60, workDays: ['MONDAY'], workStartDate: null }
const admin = { ...schedule, id: 'admin-1', name: 'Root', email: 'root@example.com', role: 'ADMIN', managerId: null, deactivatedAt: null }
const employee = { ...schedule, id: 'user-1', name: 'Bia', email: 'bia@example.com', role: 'USER', managerId: 'admin-1', deactivatedAt: null }

describe('mobile users screen deactivation', () => {
  beforeEach(() => {
    jest.clearAllMocks()
    mockAuth.isAdmin = true
    userService.listUsers.mockResolvedValue({ data: [admin, employee] })
    userService.deactivateUser.mockResolvedValue({ data: { ...employee, deactivatedAt: '2026-07-15T02:30:00.000Z' } })
    userService.reactivateUser.mockResolvedValue({ data: employee })
  })

  test('deactivates a team member after confirmation, never the admin own account', async () => {
    const alert = jest.spyOn(Alert, 'alert').mockImplementation((_title, _message, buttons) => buttons[1].onPress())
    render(<UsersScreen />)
    await waitFor(() => expect(screen.getByLabelText('Desativar Bia')).toBeTruthy())
    expect(screen.queryByLabelText('Desativar Root')).toBeNull()
    fireEvent.press(screen.getByLabelText('Desativar Bia'))
    await waitFor(() => expect(userService.deactivateUser).toHaveBeenCalledWith('user-1'))
    expect(alert).toHaveBeenCalled()
    alert.mockRestore()
  })

  test('lists deactivated accounts apart with a reactivate action', async () => {
    userService.listUsers.mockResolvedValue({ data: [admin, { ...employee, deactivatedAt: '2026-07-15T02:30:00.000Z' }] })
    render(<UsersScreen />)
    await waitFor(() => expect(screen.getByText('Desativados')).toBeTruthy())
    expect(screen.queryByLabelText('Desativar Bia')).toBeNull()
    fireEvent.press(screen.getByLabelText('Reativar Bia'))
    await waitFor(() => expect(userService.reactivateUser).toHaveBeenCalledWith('user-1'))
  })

  test('hides deactivation from managers', async () => {
    mockAuth.isAdmin = false
    render(<UsersScreen />)
    await waitFor(() => expect(screen.getByText('Bia')).toBeTruthy())
    expect(screen.queryByLabelText('Desativar Bia')).toBeNull()
  })
})
