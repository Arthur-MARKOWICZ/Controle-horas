import { useNavigate } from 'react-router-dom'
import { useAuth } from '../../hooks/useAuth'
import ui from '../../styles/ui.module.css'
import styles from './HomePlaceholderPage.module.css'

function HomePlaceholderPage() {
  const navigate = useNavigate()
  const { user, logout } = useAuth()

  const handleLogout = () => {
    logout()
    navigate('/login', { replace: true })
  }

  return (
    <main className={styles.page}>
      <h1 className={ui.pageTitle}>Olá, {user?.name}</h1>
      <p className={styles.text}>
        Login realizado com sucesso. O painel será implementado em seguida.
      </p>
      <div>
        <button className={ui.button} type="button" onClick={handleLogout}>
          Sair
        </button>
      </div>
    </main>
  )
}

export default HomePlaceholderPage
