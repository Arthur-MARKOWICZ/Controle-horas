import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import MainLayout from '../../layouts/MainLayout'
import { useAuth } from '../../hooks/useAuth'
import { useUsers } from '../../hooks/useUsers'
import * as historyService from '../../services/historyService'
import Pagination from '../../components/Pagination/Pagination'
import { getErrorMessage } from '../../utils/errorMessage'
import { formatInstantTime, formatShortDate, formatSignedDuration, getCurrentMonthRange } from '../../utils/formatTime'
import type { HistoryData, WorkLog } from '../../types/api'
import ui from '../../styles/ui.module.css'
import styles from './WorkLogAdjustmentsPage.module.css'

interface FormValues { entryAt: string; exitAt: string }
interface DateRange { startDate: string; endDate: string }
const PAGE_SIZE = 10

function toDateTimeInput(value: string): string {
  const parts = new Intl.DateTimeFormat('sv-SE', {
    timeZone: 'America/Sao_Paulo', year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(new Date(value))
  const values = Object.fromEntries(parts.filter((part) => part.type !== 'literal').map((part) => [part.type, part.value]))
  return `${values.year}-${values.month}-${values.day}T${values.hour}:${values.minute}`
}

function toInstant(value: string): string { return new Date(`${value}:00-03:00`).toISOString() }

function isValidPeriod(startDate: string, endDate: string): boolean {
  const start = new Date(`${startDate}T00:00:00`)
  const end = new Date(`${endDate}T00:00:00`)
  return !Number.isNaN(start.getTime()) && !Number.isNaN(end.getTime()) && start <= end
}

function WorkLogAdjustmentsPage() {
  const { isAdmin } = useAuth()
  const { users, isLoading: loadingUsers, error: usersError } = useUsers()
  const [userId, setUserId] = useState('')
  const [history, setHistory] = useState<HistoryData | null>(null)
  const [loadingHistory, setLoadingHistory] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [editing, setEditing] = useState<WorkLog | null>(null)
  const [form, setForm] = useState<FormValues>({ entryAt: '', exitAt: '' })
  const [offset, setOffset] = useState(0)
  const [reloadVersion, setReloadVersion] = useState(0)
  const defaultRange = useMemo(() => getCurrentMonthRange(), [])
  const [startDate, setStartDate] = useState(defaultRange.startDate)
  const [endDate, setEndDate] = useState(defaultRange.endDate)
  const [activeRange, setActiveRange] = useState<DateRange>(defaultRange)
  const [filterError, setFilterError] = useState('')

  useEffect(() => {
    // Functional update: a user picked before this effect runs must not be overwritten by the default.
    if (users.length) setUserId((current) => current || users[0]!.id)
  }, [users])

  const loadHistory = useCallback(async (targetId: string, range: DateRange, nextOffset: number) => {
    if (!targetId) return
    setLoadingHistory(true); setError('')
    try {
      const response = await historyService.getUserHistory(targetId, range.startDate, range.endDate, PAGE_SIZE, nextOffset)
      if (!response.success || !response.data) throw new Error(response.message || 'Não foi possível carregar os registros.')
      setHistory(response.data)
    } catch (requestError) {
      setHistory(null); setError(await getErrorMessage(requestError, 'Não foi possível carregar os registros.'))
    } finally { setLoadingHistory(false) }
  }, [])

  useEffect(() => { void loadHistory(userId, activeRange, offset) }, [activeRange, loadHistory, offset, reloadVersion, userId])

  const selectUser = (nextUserId: string) => {
    setOffset(0)
    setUserId(nextUserId)
  }

  const refreshHistory = () => {
    setOffset(0)
    setReloadVersion((version) => version + 1)
  }

  const applyFilter = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!isValidPeriod(startDate, endDate)) {
      setFilterError('O período deve ser válido, com a data inicial menor ou igual à data final.')
      return
    }
    setFilterError('')
    setOffset(0)
    setActiveRange({ startDate, endDate })
  }

  const startCreate = () => { setEditing(null); setForm({ entryAt: '', exitAt: '' }); setMessage('') }
  const startEdit = (log: WorkLog) => {
    if (!log.exitAt) return
    setEditing(log); setForm({ entryAt: toDateTimeInput(log.entryAt), exitAt: toDateTimeInput(log.exitAt) }); setMessage('')
  }
  const submit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!userId || !form.entryAt || !form.exitAt) return
    setSubmitting(true); setError(''); setMessage('')
    try {
      const payload = { entryAt: toInstant(form.entryAt), exitAt: toInstant(form.exitAt) }
      const response = editing
        ? await historyService.updateUserWorkLog(userId, editing.id, payload)
        : await historyService.createUserWorkLog(userId, payload)
      if (!response.success || !response.data) throw new Error(response.message || 'Não foi possível salvar o registro.')
      setMessage(editing ? 'Registro atualizado.' : 'Registro criado.')
      setEditing(null)
      setForm({ entryAt: '', exitAt: '' })
      refreshHistory()
    } catch (requestError) {
      setError(await getErrorMessage(requestError, 'Não foi possível salvar o registro.'))
    } finally { setSubmitting(false) }
  }

  const remove = async (log: WorkLog) => {
    if (!userId || !log.exitAt || !window.confirm('Deseja excluir este registro de ponto? Esta ação não pode ser desfeita.')) return
    setSubmitting(true); setError(''); setMessage('')
    try {
      const response = await historyService.deleteUserWorkLog(userId, log.id)
      if (!response.success) throw new Error(response.message || 'Não foi possível excluir o registro.')
      if (editing?.id === log.id) startCreate()
      setOffset(0)
      await loadHistory(userId, activeRange, 0)
      setMessage('Registro excluído e banco de horas recalculado.')
    } catch (requestError) {
      setError(await getErrorMessage(requestError, 'Não foi possível excluir o registro.'))
    } finally { setSubmitting(false) }
  }

  const recalculateHourBank = async () => {
    if (!userId) return
    setSubmitting(true); setError(''); setMessage('')
    try {
      const response = await historyService.recalculateUserHourBank(userId)
      if (!response.success || !response.data) throw new Error(response.message || 'Não foi possível recalcular o banco de horas.')
      setOffset(0)
      await loadHistory(userId, activeRange, 0)
      setMessage(`Banco de horas recalculado e atualizado: ${formatSignedDuration(response.data.hourBankMinutes)}.`)
    } catch (requestError) {
      setError(await getErrorMessage(requestError, 'Não foi possível recalcular o banco de horas.'))
    } finally { setSubmitting(false) }
  }

  const recalculateWorkedDays = async () => {
    if (!userId) return
    setSubmitting(true); setError(''); setMessage('')
    try {
      const response = await historyService.recalculateUserWorkedDays(userId)
      if (!response.success || !response.data) throw new Error(response.message || 'Não foi possível recalcular os totais de dias.')
      setOffset(0)
      await loadHistory(userId, activeRange, 0)
      setMessage(`Totais de dias atualizados: ${response.data.total} (${response.data.inSchedule} na jornada e ${response.data.outsideSchedule} fora da jornada).`)
    } catch (requestError) {
      setError(await getErrorMessage(requestError, 'Não foi possível recalcular os totais de dias.'))
    } finally { setSubmitting(false) }
  }

  const logs = history?.days.flatMap((day) => day.workLogs.map((log) => ({ date: day.date, log }))) ?? []

  const feedback = error || message

  return <MainLayout><main className={ui.page}>
    <header className={ui.pageHeader}>
      <div>
        <h1 className={ui.pageTitle}>Ajustes de ponto</h1>
        <p className={ui.pageSubtitle}>{isAdmin ? 'Crie registros esquecidos, corrija entrada e saída ou recalcule o banco de horas.' : 'Recalcule o banco de horas dos usuários do seu time.'}</p>
      </div>
    </header>
    <div className={ui.stack}>
      <section className={ui.panel} aria-label="Usuário e período">
        <form className={`${ui.form} ${styles.filterForm}`} onSubmit={applyFilter}>
          <label className={`${ui.field} ${styles.userField}`} htmlFor="adjustment-user"><span className={ui.label}>Usuário</span>
            <select className={ui.input} id="adjustment-user" value={userId} disabled={loadingUsers || submitting} onChange={(event) => selectUser(event.target.value)}>
              {users.map((user) => <option key={user.id} value={user.id}>{user.name} — {user.email}</option>)}
            </select>
          </label>
          <label className={ui.field} htmlFor="adjustment-start-date"><span className={ui.label}>Data inicial</span>
            <input className={ui.input} id="adjustment-start-date" type="date" value={startDate} disabled={loadingHistory || submitting} onChange={(event) => setStartDate(event.target.value)} />
          </label>
          <label className={ui.field} htmlFor="adjustment-end-date"><span className={ui.label}>Data final</span>
            <input className={ui.input} id="adjustment-end-date" type="date" value={endDate} disabled={loadingHistory || submitting} onChange={(event) => setEndDate(event.target.value)} />
          </label>
          <button className={ui.button} type="submit" disabled={loadingHistory || submitting || !userId}>{loadingHistory ? 'Carregando...' : 'Filtrar registros'}</button>
        </form>
        <p className={`${ui.panelSubtitle} ${styles.hint}`}>Escolha o período para localizar registros importados ou ajustar lançamentos anteriores.</p>
        {usersError && <p className={`${ui.fieldError} ${styles.hint}`} role="alert">{usersError}</p>}
        {filterError && <p className={`${ui.fieldError} ${styles.hint}`} role="alert">{filterError}</p>}
      </section>

      {feedback && <p className={error ? ui.error : ui.success} role={error ? 'alert' : 'status'}>{feedback}</p>}

      <div className={styles.recalculations}>
        <section className={`${ui.panel} ${styles.recalculation}`} aria-label="Recálculo do banco de horas">
          <div>
            <h2 className={ui.panelTitle}>Banco de horas</h2>
            <p className={ui.panelSubtitle}>Recalcula todos os lançamentos do usuário e substitui o saldo armazenado.</p>
          </div>
          <div className={ui.formActions}>
            <button className={ui.button} type="button" disabled={submitting || loadingHistory || !userId} onClick={() => void recalculateHourBank()}>{submitting ? 'Recalculando...' : 'Recalcular banco de horas'}</button>
          </div>
        </section>
        <section className={`${ui.panel} ${styles.recalculation}`} aria-label="Recálculo dos dias trabalhados">
          <div>
            <h2 className={ui.panelTitle}>Dias trabalhados</h2>
            <p className={ui.panelSubtitle}>Recalcula os totais absolutos de dias dentro e fora da jornada.</p>
          </div>
          <div className={ui.formActions}>
            <button className={ui.button} type="button" disabled={submitting || loadingHistory || !userId} onClick={() => void recalculateWorkedDays()}>{submitting ? 'Recalculando...' : 'Recalcular totais de dias'}</button>
            <Link className={ui.button} to="/settings/work-logs/outside-schedule">Ver dias fora da jornada</Link>
          </div>
        </section>
      </div>

      {isAdmin && <section className={ui.panel} aria-label={editing ? 'Editar registro' : 'Novo registro'}>
        <div className={ui.panelHeader}>
          <div>
            <h2 className={ui.panelTitle}>{editing ? 'Editar registro' : 'Novo registro'}</h2>
            <p className={ui.panelSubtitle}>Os horários são interpretados no fuso de São Paulo. Registros não podem se sobrepor.</p>
          </div>
        </div>
        <form className={ui.form} onSubmit={submit}>
          <div className={ui.fieldRow}>
            <label className={ui.field}><span className={ui.label}>Entrada</span><input className={`${ui.input} ${styles.timeInput}`} type="datetime-local" value={form.entryAt} required disabled={submitting || !userId} onChange={(event) => setForm({ ...form, entryAt: event.target.value })} /></label>
            <label className={ui.field}><span className={ui.label}>Saída</span><input className={`${ui.input} ${styles.timeInput}`} type="datetime-local" value={form.exitAt} required disabled={submitting || !userId} onChange={(event) => setForm({ ...form, exitAt: event.target.value })} /></label>
          </div>
          <div className={ui.formActions}>
            <button className={ui.buttonPrimary} type="submit" disabled={submitting || !userId}>{submitting ? 'Salvando...' : editing ? 'Salvar alteração' : 'Criar registro'}</button>
            {editing && <button className={ui.button} type="button" onClick={startCreate}>Cancelar edição</button>}
          </div>
        </form>
      </section>}

      <section className={ui.panel} aria-label="Registros do período">
        <div className={ui.panelHeader}>
          <div>
            <h2 className={ui.panelTitle}>Registros de {formatShortDate(activeRange.startDate)} a {formatShortDate(activeRange.endDate)}</h2>
            {history && <p className={ui.panelSubtitle}>Banco de horas atual: <span className={`${ui.duration} ${history.hourBankMinutes < 0 ? ui.late : ''}`}>{formatSignedDuration(history.hourBankMinutes)}</span></p>}
          </div>
          {loadingHistory && <span className={ui.muted}>Carregando...</span>}
        </div>
        {!loadingHistory && logs.length === 0 && <p className={ui.empty}>Nenhum registro encontrado neste período.</p>}
        {logs.length > 0 && <div className={ui.tableWrap}><table className={ui.table}>
          <thead><tr><th scope="col">Data</th><th scope="col">Entrada</th><th scope="col">Saída</th>{isAdmin && <th scope="col"><span className={ui.visuallyHidden}>Ações</span></th>}</tr></thead>
          <tbody>
            {logs.map(({ date, log }) => <tr key={`${date}-${log.id}`}>
              <td>{formatShortDate(date)}</td>
              <td className={ui.time}>{formatInstantTime(log.entryAt)}</td>
              <td className={log.exitAt ? ui.time : `${ui.time} ${ui.waiting}`}>{log.exitAt ? formatInstantTime(log.exitAt) : '--:--'}</td>
              {isAdmin && <td><div className={styles.rowActions}>
                <button className={`${ui.button} ${ui.buttonSmall}`} type="button" disabled={!log.exitAt || submitting} onClick={() => startEdit(log)}>Editar</button>
                <button className={`${ui.buttonDanger} ${ui.buttonSmall}`} type="button" disabled={!log.exitAt || submitting} onClick={() => void remove(log)}>Excluir</button>
              </div></td>}
            </tr>)}
          </tbody>
        </table></div>}
        <Pagination pagination={history?.pagination} disabled={loadingHistory || submitting} onPageChange={setOffset} />
      </section>
    </div>
  </main></MainLayout>
}

export default WorkLogAdjustmentsPage
