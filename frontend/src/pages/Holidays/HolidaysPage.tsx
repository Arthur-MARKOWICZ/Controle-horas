import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import MainLayout from '../../layouts/MainLayout'
import HolidayRuleModal from '../../components/HolidayRuleModal/HolidayRuleModal'
import { useAuth } from '../../hooks/useAuth'
import { useUsers } from '../../hooks/useUsers'
import * as holidayService from '../../services/holidayService'
import { getErrorMessage } from '../../utils/errorMessage'
import { formatShortDate } from '../../utils/formatTime'
import type { HolidayDay, HolidayKind, HolidayScope } from '../../types/api'
import ui from '../../styles/ui.module.css'
import styles from './HolidaysPage.module.css'

const WEEK_DAY_LABELS = ['Dom', 'Seg', 'Ter', 'Qua', 'Qui', 'Sex', 'Sáb']

const KIND_LABELS: Record<HolidayKind, string> = {
  HOLIDAY: 'Feriado',
  OBSERVED: 'Folga transferida',
  BRIDGE: 'Emenda',
  VACATION: 'Férias',
}

const SCOPE_LABELS: Record<HolidayScope, string> = {
  NATIONAL: 'Nacional',
  SUBDIVISION: 'Estadual',
  MUNICIPAL: 'Municipal',
  COMPANY: 'Empresa',
}

function currentMonth(reference: Date = new Date()): string {
  return new Intl.DateTimeFormat('sv-SE', {
    timeZone: 'America/Sao_Paulo', year: 'numeric', month: '2-digit',
  }).format(reference)
}

function monthRange(month: string): { startDate: string; endDate: string } {
  const [year, monthNumber] = month.split('-').map(Number) as [number, number]
  const lastDay = new Date(Date.UTC(year, monthNumber, 0)).getUTCDate()
  return { startDate: `${month}-01`, endDate: `${month}-${String(lastDay).padStart(2, '0')}` }
}

function shiftMonth(month: string, amount: number): string {
  const [year, monthNumber] = month.split('-').map(Number) as [number, number]
  const shifted = new Date(Date.UTC(year, monthNumber - 1 + amount, 1))
  return `${shifted.getUTCFullYear()}-${String(shifted.getUTCMonth() + 1).padStart(2, '0')}`
}

function monthLabel(month: string): string {
  const [year, monthNumber] = month.split('-').map(Number) as [number, number]
  return new Intl.DateTimeFormat('pt-BR', { month: 'long', year: 'numeric', timeZone: 'UTC' })
    .format(new Date(Date.UTC(year, monthNumber - 1, 1)))
}

/** Days of the month preceded by blanks so the first day lands on its week day column. */
function monthCells(month: string): Array<string | null> {
  const [year, monthNumber] = month.split('-').map(Number) as [number, number]
  const firstWeekDay = new Date(Date.UTC(year, monthNumber - 1, 1)).getUTCDay()
  const lastDay = new Date(Date.UTC(year, monthNumber, 0)).getUTCDate()
  const cells: Array<string | null> = Array.from({ length: firstWeekDay }, () => null)
  for (let day = 1; day <= lastDay; day++) cells.push(`${month}-${String(day).padStart(2, '0')}`)
  return cells
}

function HolidaysPage() {
  const { isAdmin, canManageUsers, user } = useAuth()
  const { users } = useUsers()
  const [month, setMonth] = useState(currentMonth)
  const [days, setDays] = useState<HolidayDay[]>([])
  const [loading, setLoading] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [editing, setEditing] = useState<HolidayDay | null>(null)
  const [savingRule, setSavingRule] = useState(false)
  const [ruleError, setRuleError] = useState('')
  const [creating, setCreating] = useState(false)
  const [newDate, setNewDate] = useState('')
  const [newName, setNewName] = useState('')
  const [newSubdivision, setNewSubdivision] = useState('')

  // The organization root is the ADMIN that public registration created, the one without a creator.
  const isOrganizationRoot = useMemo(
    () => isAdmin && users.some((candidate) => candidate.id === user?.userId && candidate.createdById === null),
    [isAdmin, user?.userId, users],
  )

  const load = useCallback(async (targetMonth: string) => {
    const { startDate, endDate } = monthRange(targetMonth)
    setLoading(true); setError('')
    try {
      const response = await holidayService.getHolidays(startDate, endDate)
      if (!response.success || !response.data) throw new Error(response.message)
      setDays(response.data.days)
    } catch (requestError) {
      setDays([]); setError(await getErrorMessage(requestError, 'Não foi possível carregar os feriados.'))
    } finally { setLoading(false) }
  }, [])
  useEffect(() => { void load(month) }, [load, month])

  const byDate = useMemo(() => {
    const grouped = new Map<string, HolidayDay[]>()
    for (const day of days) grouped.set(day.date, [...(grouped.get(day.date) || []), day])
    return grouped
  }, [days])
  // Vacations share the calendar but are not holidays: they have no rule to configure or remove.
  const holidayDays = useMemo(() => days.filter((day) => day.kind !== 'VACATION'), [days])
  const daysOff = useMemo(() => days.filter((day) => day.dayOff), [days])
  const cells = useMemo(() => monthCells(month), [month])

  const saveRule = async (payload: { userIds: string[] | null; dayOff: boolean; notes: string | null }) => {
    if (!editing) return
    setSavingRule(true); setRuleError(''); setMessage('')
    try {
      const response = await holidayService.saveHolidayRule(editing.holidayId, payload)
      if (!response.success || !response.data) throw new Error(response.message)
      setEditing(null)
      setMessage('Regra salva. Recalcule o banco de horas dos usuários afetados.')
      await load(month)
    } catch (requestError) {
      setRuleError(await getErrorMessage(requestError, 'Não foi possível salvar a regra.'))
    } finally { setSavingRule(false) }
  }

  const createHoliday = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setCreating(true); setError(''); setMessage('')
    try {
      const response = await holidayService.createHoliday({
        date: newDate, name: newName.trim(), scope: 'MUNICIPAL',
        subdivisionCode: newSubdivision.trim() || null,
      })
      if (!response.success || !response.data) throw new Error(response.message)
      setNewDate(''); setNewName(''); setNewSubdivision('')
      setMessage('Feriado cadastrado. Recalcule o banco de horas dos usuários afetados.')
      setMonth(newDate.slice(0, 7))
      await load(newDate.slice(0, 7))
    } catch (requestError) {
      setError(await getErrorMessage(requestError, 'Não foi possível cadastrar o feriado.'))
    } finally { setCreating(false) }
  }

  const removeHoliday = async (day: HolidayDay) => {
    if (!window.confirm(`Remover o feriado "${day.name}"? As regras dele também serão removidas.`)) return
    setCreating(true); setError(''); setMessage('')
    try {
      const response = await holidayService.deleteHoliday(day.holidayId)
      if (!response.success) throw new Error(response.message)
      setMessage('Feriado removido. Recalcule o banco de horas dos usuários afetados.')
      await load(month)
    } catch (requestError) {
      setError(await getErrorMessage(requestError, 'Não foi possível remover o feriado.'))
    } finally { setCreating(false) }
  }

  const resync = async () => {
    setSyncing(true); setError(''); setMessage('')
    try {
      const response = await holidayService.syncHolidays(Number(month.slice(0, 4)))
      if (!response.success || !response.data) throw new Error(response.message)
      setMessage(`${response.data.holidayCount} feriados sincronizados para ${response.data.year}.`)
      await load(month)
    } catch (requestError) {
      setError(await getErrorMessage(requestError, 'Não foi possível sincronizar os feriados.'))
    } finally { setSyncing(false) }
  }

  const feedback = (error || message) && (
    <p className={error ? ui.error : ui.success} role={error ? 'alert' : 'status'}>{error || message}</p>
  )

  return <MainLayout><main className={`${ui.page} ${ui.stack}`}>
    <header className={styles.header}>
      <div>
        <h1 className={ui.pageTitle}>Feriados</h1>
        <p className={ui.pageSubtitle}>Consulte os feriados do mês e quais deles são dia de folga.</p>
      </div>
      <div className={ui.headerActions}>
        {canManageUsers && <Link className={ui.button} to="/settings/holidays/rules">Ver regras</Link>}
        {isAdmin && (
          <button type="button" className={ui.button} disabled={syncing || loading} onClick={() => void resync()}>
            {syncing ? 'Sincronizando...' : 'Ressincronizar ano'}
          </button>
        )}
      </div>
    </header>

    {feedback}

    <section className={ui.panel} aria-label="Calendário do mês">
      <div className={styles.monthNav}>
        <button type="button" className={`${ui.button} ${ui.buttonSmall}`} disabled={loading} onClick={() => setMonth((current) => shiftMonth(current, -1))}>Mês anterior</button>
        <h2 className={`${ui.panelTitle} ${styles.monthLabel}`}>{monthLabel(month)}</h2>
        <button type="button" className={`${ui.button} ${ui.buttonSmall}`} disabled={loading} onClick={() => setMonth((current) => shiftMonth(current, 1))}>Próximo mês</button>
      </div>

      <div className={ui.tableWrap}>
        <div className={styles.grid}>
          {WEEK_DAY_LABELS.map((label) => <div className={styles.weekDay} key={label}>{label}</div>)}
          {cells.map((date, index) => {
            if (!date) return <div key={`empty-${index}`} />
            const entries = byDate.get(date) || []
            const isDayOff = entries.some((entry) => entry.dayOff)
            const className = [styles.day, isDayOff ? styles.dayOff : entries.length ? styles.dayNote : ''].filter(Boolean).join(' ')
            return <div className={className} key={date}>
              <span className={styles.dayNumber}>{Number(date.slice(8))}</span>
              {entries.map((entry) => (
                <span className={styles.dayName} key={`${entry.holidayId}-${entry.kind}`}>
                  {entry.kind === 'BRIDGE' ? `Emenda · ${entry.name}` : entry.name}
                </span>
              ))}
            </div>
          })}
        </div>
      </div>
    </section>

    <section className={ui.panel}>
      <div className={ui.panelHeader}><h2 className={ui.panelTitle}>Feriados do mês</h2></div>
      {loading && <p className={ui.empty}>Carregando...</p>}
      {!loading && holidayDays.length === 0 && <p className={ui.empty}>Nenhum feriado encontrado neste mês.</p>}
      {holidayDays.length > 0 && <div className={ui.tableWrap}>
        <table className={ui.table}>
          <thead>
            <tr>
              <th scope="col">Data</th>
              <th scope="col">Nome</th>
              <th scope="col">Tipo</th>
              <th scope="col">Carga do dia</th>
              {(canManageUsers || isOrganizationRoot) && <th scope="col"><span className={ui.visuallyHidden}>Ações</span></th>}
            </tr>
          </thead>
          <tbody>
            {holidayDays.map((day) => <tr key={`${day.holidayId}-${day.kind}-${day.date}`}>
              <td className={ui.duration}>{formatShortDate(day.date)}</td>
              <td>
                <span className={styles.name}>{day.name}</span>
                <span className={styles.detail}>{SCOPE_LABELS[day.scope]}{day.subdivisionCode ? ` · ${day.subdivisionCode}` : ''}</span>
              </td>
              <td>
                {day.kind === 'HOLIDAY'
                  ? KIND_LABELS[day.kind]
                  : `${KIND_LABELS[day.kind]} · feriado em ${formatShortDate(day.holidayDate)}`}
              </td>
              <td>
                <span className={day.dayOff ? undefined : ui.muted}>{day.dayOff ? 'Folga' : 'Dia normal'}</span>
                {day.ruleId && <span className={styles.detail}>Regra da empresa</span>}
              </td>
              {(canManageUsers || isOrganizationRoot) && <td>
                <div className={styles.rowActions}>
                  {canManageUsers && (
                    <button type="button" className={`${ui.button} ${ui.buttonSmall}`} onClick={() => { setRuleError(''); setEditing(day) }}>
                      Configurar
                    </button>
                  )}
                  {isOrganizationRoot && day.source === 'MANUAL' && (
                    <button type="button" className={`${ui.buttonDanger} ${ui.buttonSmall}`} disabled={creating} onClick={() => void removeHoliday(day)}>
                      Remover
                    </button>
                  )}
                </div>
              </td>}
            </tr>)}
          </tbody>
        </table>
      </div>}
    </section>

    <section className={ui.panel}>
      <div className={ui.panelHeader}><h2 className={ui.panelTitle}>Dias de folga</h2></div>
      {daysOff.length === 0
        ? <p className={ui.empty}>Nenhum dia de folga neste mês.</p>
        : <div className={ui.tableWrap}>
          <table className={ui.table}>
            <thead>
              <tr><th scope="col">Data</th><th scope="col">Nome</th><th scope="col">Tipo</th></tr>
            </thead>
            <tbody>
              {daysOff.map((day) => <tr key={`${day.holidayId}-${day.kind}-${day.date}`}>
                <td className={ui.duration}>{formatShortDate(day.date)}</td>
                <td>{day.name}</td>
                <td>{KIND_LABELS[day.kind]}</td>
              </tr>)}
            </tbody>
          </table>
        </div>}
    </section>

    {isOrganizationRoot && (
      <section className={ui.panel}>
        <div className={ui.panelHeader}>
          <div>
            <h2 className={ui.panelTitle}>Cadastrar feriado da empresa</h2>
            <p className={ui.panelSubtitle}>Feriados municipais não existem na fonte pública e precisam ser cadastrados aqui.</p>
          </div>
        </div>
        <form className={styles.createForm} onSubmit={(event) => void createHoliday(event)}>
          <div className={ui.field}>
            <label className={ui.label} htmlFor="new-holiday-date">Data</label>
            <input id="new-holiday-date" className={ui.input} type="date" value={newDate} required disabled={creating} onChange={(event) => setNewDate(event.target.value)} />
          </div>
          <div className={ui.field}>
            <label className={ui.label} htmlFor="new-holiday-name">Nome</label>
            <input id="new-holiday-name" className={ui.input} type="text" value={newName} required maxLength={160} disabled={creating} onChange={(event) => setNewName(event.target.value)} />
          </div>
          <div className={ui.field}>
            <label className={ui.label} htmlFor="new-holiday-subdivision">Estado (opcional)</label>
            <input id="new-holiday-subdivision" className={ui.input} type="text" value={newSubdivision} placeholder="BR-SP" maxLength={10} disabled={creating} onChange={(event) => setNewSubdivision(event.target.value)} />
          </div>
          <button type="submit" className={ui.buttonPrimary} disabled={creating || !newDate || !newName.trim()}>
            {creating ? 'Salvando...' : 'Cadastrar'}
          </button>
        </form>
      </section>
    )}

    {editing && (
      <HolidayRuleModal
        holiday={editing}
        users={users}
        canManageOrganization={isOrganizationRoot}
        submitting={savingRule}
        error={ruleError}
        onSave={(payload) => void saveRule(payload)}
        onClose={() => setEditing(null)}
      />
    )}
  </main></MainLayout>
}

export default HolidaysPage
