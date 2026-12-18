import { useEffect, useState, type ReactNode } from 'react'
import { NavLink, useLocation, useNavigate } from 'react-router-dom'
import ThemeSwitcher from '../components/ThemeSwitcher/ThemeSwitcher'
import { useAuth } from '../hooks/useAuth'
import styles from './MainLayout.module.css'

interface NavItem { to: string; label: string; end?: boolean; visible: boolean }

const ROLE_LABELS: Record<string, string> = { ADMIN: 'Admin', MANAGER: 'Gestor', USER: 'Colaborador' }

function MainLayout({ children }: { children: ReactNode }) {
  const navigate = useNavigate()
  const location = useLocation()
  const { user, logout, canManageUsers, isAdmin } = useAuth()
  const [menuOpen, setMenuOpen] = useState(false)

  useEffect(() => { setMenuOpen(false) }, [location.pathname])

  const handleLogout = async () => {
    await logout()
    navigate('/login', { replace: true })
  }

  const items: NavItem[] = [
    { to: '/', label: 'Painel', end: true, visible: true },
    { to: '/history', label: 'Histórico', visible: true },
    { to: '/justifications', label: 'Justificativas', visible: true },
    { to: '/vacations', label: 'Férias', visible: true },
    { to: '/holidays', label: 'Feriados', visible: true },
    { to: '/settings/work-logs', label: 'Ajustes de ponto', visible: canManageUsers },
    { to: '/import', label: 'Importação', visible: isAdmin },
    { to: '/settings/schedule', label: 'Jornada', visible: true },
    { to: '/settings/users', label: 'Usuários', visible: canManageUsers },
    { to: '/settings/account', label: 'Minha conta', visible: true },
  ]

  return (
    <div className={styles.shell}>
      <header className={styles.mobileBar}>
        <span className={styles.brand}>Controle de horas</span>
        <button
          type="button"
          className={styles.menuButton}
          aria-expanded={menuOpen}
          aria-controls="main-navigation"
          onClick={() => setMenuOpen((open) => !open)}
        >
          {menuOpen ? 'Fechar' : 'Menu'}
        </button>
      </header>

      {menuOpen && <div className={styles.scrim} onClick={() => setMenuOpen(false)} aria-hidden="true" />}

      <aside id="main-navigation" className={menuOpen ? `${styles.side} ${styles.sideOpen}` : styles.side}>
        <span className={`${styles.brand} ${styles.sideBrand}`}>Controle de horas</span>
        <nav aria-label="Navegação principal">
          <ul className={styles.navList}>
            {items.filter((item) => item.visible).map((item) => (
              <li key={item.to}>
                <NavLink
                  to={item.to}
                  end={item.end}
                  className={({ isActive }) => (isActive ? `${styles.navLink} ${styles.active}` : styles.navLink)}
                >
                  {item.label}
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>
        <div className={styles.sideFooter}>
          <p className={styles.user}>
            <span className={styles.userName}>{user?.name}</span>
            {user?.role && <span className={styles.userRole}>{ROLE_LABELS[user.role] ?? user.role}</span>}
          </p>
          <ThemeSwitcher />
          <button className={styles.logout} type="button" onClick={handleLogout}>Sair</button>
        </div>
      </aside>

      <div className={styles.work}>{children}</div>
    </div>
  )
}

export default MainLayout
