import { useEffect, useState } from 'react'
import { Outlet } from 'react-router-dom'
import FlapNumber from '../components/FlapNumber/FlapNumber'
import styles from './AuthLayout.module.css'

const CLOCK_REFRESH_MS = 15_000
const clockFormatter = new Intl.DateTimeFormat('pt-BR', { timeZone: 'America/Sao_Paulo', hour: '2-digit', minute: '2-digit' })

function useSaoPauloClock() {
  const [now, setNow] = useState(() => clockFormatter.format(new Date()))
  useEffect(() => {
    const timer = window.setInterval(() => setNow(clockFormatter.format(new Date())), CLOCK_REFRESH_MS)
    return () => window.clearInterval(timer)
  }, [])
  return now
}

function AuthLayout() {
  const now = useSaoPauloClock()
  return (
    <div className={styles.page}>
      <aside className={styles.board}>
        <p className={styles.brand}>Controle de horas</p>
        <div className={styles.clock}>
          <span className={styles.clockLabel}>Agora em Brasília</span>
          <FlapNumber value={now} size="lg" />
        </div>
      </aside>
      <main className={styles.content}>
        <div className={styles.column}>
          <Outlet />
        </div>
      </main>
    </div>
  )
}

export default AuthLayout
