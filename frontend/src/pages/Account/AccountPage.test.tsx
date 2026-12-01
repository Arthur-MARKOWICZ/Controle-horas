import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../../contexts/ThemeContext'
import AccountPage from './AccountPage'

const useAuthMock = vi.fn()

vi.mock('../../hooks/useAuth', () => ({
  useAuth: () => useAuthMock(),
}))

vi.mock('../../services/authService', () => ({
  changePassword: vi.fn(),
}))

function renderAccount() {
  return render(
    <MemoryRouter>
      <ThemeProvider>
        <AccountPage />
      </ThemeProvider>
    </MemoryRouter>,
  )
}

describe('AccountPage', () => {
  beforeEach(() => {
    useAuthMock.mockReturnValue({
      user: { userId: '1', name: 'Ana Souza', email: 'ana@example.com', role: 'MANAGER' },
      logout: vi.fn(),
    })
  })

  it('shows account data, appearance and password panels', () => {
    renderAccount()

    expect(screen.getByRole('heading', { level: 1, name: 'Minha conta' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Aparência' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Alterar senha' })).toBeInTheDocument()
    expect(screen.getByText('ana@example.com')).toBeInTheDocument()
    expect(screen.getAllByText('Gestor').length).toBeGreaterThan(0)
  })

  it('switches theme from the appearance panel', () => {
    renderAccount()

    const appearance = screen.getByRole('heading', { name: 'Aparência' }).closest('section')
    const graphite = appearance?.querySelector('[role="radio"]:last-child') as HTMLElement
    fireEvent.click(graphite)

    expect(graphite).toHaveAttribute('aria-checked', 'true')
    expect(document.documentElement.dataset.theme).toBe('graphite')
  })
})
