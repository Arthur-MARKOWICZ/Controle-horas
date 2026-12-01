import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import MainLayout from '../../layouts/MainLayout'
import { useAuth } from '../../hooks/useAuth'
import { useUsers } from '../../hooks/useUsers'
import * as historyService from '../../services/historyService'
import Pagination from '../../components/Pagination/Pagination'
import { getErrorMessage } from '../../utils/errorMessage'
import { formatInstantTime, formatShortDate, formatWorkload } from '../../utils/formatTime'
import type { OutsideScheduleWorkDaysData, WorkLog } from '../../types/api'
import ui from '../../styles/ui.module.css'
import styles from './OutsideScheduleWorkDaysPage.module.css'

const PAGE_SIZE = 10

function toDateTimeInput(value: string): string {
  const parts = new Intl.DateTimeFormat('sv-SE', {
    timeZone: 'America/Sao_Paulo', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(new Date(value))
  const values = Object.fromEntries(parts.filter((part) => part.type !== 'literal').map((part) => [part.type, part.value]))
  return `${values.year}-${values.month}-${values.day}T${values.hour}:${values.minute}`
}

function OutsideScheduleWorkDaysPage() {
  const { isAdmin } = useAuth()
  const { users, isLoading: loadingUsers, error: usersError } = useUsers()
  const [userId, setUserId] = useState('')
  const [data, setData] = useState<OutsideScheduleWorkDaysData | null>(null)
  const [offset, setOffset] = useState(0)
  const [loading, setLoading] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [editing, setEditing] = useState<WorkLog | null>(null)
  const [entryAt, setEntryAt] = useState('')
  const [exitAt, setExitAt] = useState('')

  useEffect(() => { if (!userId && users.length) setUserId(users[0]!.id) }, [userId, users])
  const load = useCallback(async (targetId: string, nextOffset: number) => {
    if (!targetId) return
    setLoading(true); setError('')
    try {
      const response = await historyService.getUserOutsideScheduleWorkDays(targetId, PAGE_SIZE, nextOffset)
      if (!response.success || !response.data) throw new Error(response.message)
      setData(response.data)
    } catch (requestError) {
      setData(null); setError(await getErrorMessage(requestError, 'Não foi possível carregar os dias fora da jornada.'))
    } finally { setLoading(false) }
  }, [])
  useEffect(() => { void load(userId, offset) }, [load, offset, userId])

  const edit = (log: WorkLog) => {
    if (!log.exitAt) return
    setEditing(log); setEntryAt(toDateTimeInput(log.entryAt)); setExitAt(toDateTimeInput(log.exitAt)); setMessage('')
  }
  const save = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!editing || !userId || !entryAt || !exitAt) return
    setSubmitting(true); setError(''); setMessage('')
    try {
      const response = await historyService.updateUserWorkLog(userId, editing.id, {
        entryAt: new Date(`${entryAt}:00-03:00`).toISOString(), exitAt: new Date(`${exitAt}:00-03:00`).toISOString(),
      })
      if (!response.success) throw new Error(response.message)
      setEditing(null); await load(userId, 0); setOffset(0); setMessage('Registro atualizado.')
    } catch (requestError) { setError(await getErrorMessage(requestError, 'Não foi possível atualizar o registro.')) } finally { setSubmitting(false) }
  }
  const remove = async (log: WorkLog) => {
    if (!userId || !window.confirm('Deseja excluir este registro de ponto? Esta ação não pode ser desfeita.')) return
    setSubmitting(true); setError(''); setMessage('')
    try {
      const response = await historyService.deleteUserWorkLog(userId, log.id)
      if (!response.success) throw new Error(response.message)
      if (editing?.id === log.id) setEditing(null)
      await load(userId, 0); setOffset(0); setMessage('Registro excluído.')
    } catch (requestError) { setError(await getErrorMessage(requestError, 'Não foi possível excluir o registro.')) } finally { setSubmitting(false) }
  }

  return <MainLayout><main className={ui.page}>
    <header className={ui.pageHeader}>
      <div>
        <h1 className={ui.pageTitle}>Dias fora da escala</h1>
        <p className={ui.pageSubtitle}>Dias com trabalho registrado fora da jornada vigente naquela data.</p>
      </div>
      <div className={ui.headerActions}><Link className={ui.button} to="/settings/work-logs">Voltar aos ajustes de ponto</Link></div>
    </header>

    <div className={ui.stack}>
      <section className={ui.panel} aria-label="Filtro">
        <div className={`${ui.field} ${styles.filter}`}>
          <label className={ui.label} htmlFor="outside-schedule-user">Usuário</label>
          <select id="outside-schedule-user" className={ui.input} value={userId} disabled={loadingUsers || submitting} onChange={(event) => { setOffset(0); setUserId(event.target.value) }}>
            {users.map((user) => <option key={user.id} value={user.id}>{user.name} — {user.email}</option>)}
          </select>
        </div>
        {usersError && <p className={ui.fieldError} role="alert">{usersError}</p>}
      </section>

      {isAdmin && editing && <section className={ui.panel}>
        <div className={ui.panelHeader}><h2 className={ui.panelTitle}>Editar registro</h2></div>
        <form className={ui.form} onSubmit={save}>
          <div className={ui.fieldRow}>
            <div className={ui.field}><label className={ui.label} htmlFor="outside-schedule-entry">Entrada</label><input id="outside-schedule-entry" className={`${ui.input} ${styles.timeInput}`} type="datetime-local" value={entryAt} required onChange={(event) => setEntryAt(event.target.value)} /></div>
            <div className={ui.field}><label className={ui.label} htmlFor="outside-schedule-exit">Saída</label><input id="outside-schedule-exit" className={`${ui.input} ${styles.timeInput}`} type="datetime-local" value={exitAt} required onChange={(event) => setExitAt(event.target.value)} /></div>
          </div>
          <div className={ui.formActions}>
            <button type="button" className={ui.button} onClick={() => setEditing(null)}>Cancelar</button>
            <button type="submit" className={ui.buttonPrimary} disabled={submitting}>{submitting ? 'Salvando...' : 'Salvar alteração'}</button>
          </div>
        </form>
      </section>}

      {(error || message) && <p className={error ? ui.error : ui.success} role={error ? 'alert' : 'status'}>{error || message}</p>}

      <section className={ui.panel}>
        <div className={ui.panelHeader}>
          <div><h2 className={ui.panelTitle}>Dias encontrados</h2><p className={ui.panelSubtitle}>Cada data é classificada pela jornada vigente naquele dia.</p></div>
          {loading && <span className={ui.muted} role="status">Carregando...</span>}
        </div>
        {!loading && data?.days.length === 0 && <p className={ui.empty}>Nenhum dia fora da escala foi encontrado.</p>}
        {data && data.days.length > 0 && <div className={ui.tableWrap}><table className={ui.table}>
          <thead><tr><th scope="col">Data</th><th scope="col">Registros</th><th scope="col">Trabalhado</th></tr></thead>
          <tbody>{data.days.map((day) => <tr key={day.date}>
            <th scope="row" className={styles.date}>{formatShortDate(day.date)}</th>
            <td><ul className={styles.logs}>{day.workLogs.map((log) => <li key={log.id} className={styles.log}>
              <span className={ui.time}>{formatInstantTime(log.entryAt)} – {formatInstantTime(log.exitAt)}</span>
              {isAdmin && <span className={styles.logActions}>
                <button type="button" className={`${ui.button} ${ui.buttonSmall}`} disabled={submitting} onClick={() => edit(log)}>Editar</button>
                <button type="button" className={`${ui.buttonDanger} ${ui.buttonSmall}`} disabled={submitting} onClick={() => void remove(log)}>Excluir</button>
              </span>}
            </li>)}</ul></td>
            <td className={ui.duration}>{formatWorkload(day.workedMinutes)}</td>
          </tr>)}</tbody>
        </table></div>}
        <Pagination pagination={data?.pagination} disabled={loading || submitting} onPageChange={setOffset} />
      </section>
    </div>
  </main></MainLayout>
}

export default OutsideScheduleWorkDaysPage
