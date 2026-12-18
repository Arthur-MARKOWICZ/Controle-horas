import { useEffect, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { useForm } from 'react-hook-form'
import MainLayout from '../../layouts/MainLayout'
import FlapNumber, { type FlapTone } from '../../components/FlapNumber/FlapNumber'
import TimeCardTable from '../../components/TimeCardTable/TimeCardTable'
import { useDashboard } from '../../hooks/useDashboard'
import { useHistory } from '../../hooks/useHistory'
import {
  formatInstantTime,
  formatSignedDuration,
  formatTimeInput,
  formatWorkload,
  getCurrentWeekRange,
} from '../../utils/formatTime'
import { normalizeWorkDays } from '../../utils/workDays'
import ui from '../../styles/ui.module.css'
import styles from './DashboardPage.module.css'
import type { DashboardData, HolidayDay, WorkLog } from '../../types/api'

interface WorkloadFormValues { standardEntryTime: string; standardExitTime: string }

const EMPTY_TIME = '--:--'

function resolveStatusLabel(workLog: WorkLog) {
  if (!workLog.exitAt) {
    return 'Em andamento'
  }
  if (workLog.closeReason === 'LUNCH') {
    return 'Almoço'
  }
  if (workLog.closeReason === 'PAUSE') {
    return 'Pausa'
  }
  return 'Saída'
}

function holidayNotice(holiday: HolidayDay): string {
  if (holiday.kind === 'VACATION') return '— férias: hoje não há carga de trabalho prevista.'
  if (holiday.kind === 'BRIDGE') return '— emenda de feriado: hoje não há carga de trabalho prevista.'
  if (holiday.kind === 'OBSERVED') return '— folga transferida deste feriado: hoje não há carga de trabalho prevista.'
  return holiday.dayOff
    ? '— feriado: hoje não há carga de trabalho prevista.'
    : '— feriado, mas a carga de trabalho de hoje continua valendo.'
}

/** "2026-11-30" → "Segunda, 30 de novembro". */
function formatDayTitle(date: string): string {
  const day = new Date(`${date}T12:00:00Z`)
  const weekday = new Intl.DateTimeFormat('pt-BR', { weekday: 'long', timeZone: 'UTC' })
    .format(day)
    .replace('-feira', '')
  const dayAndMonth = new Intl.DateTimeFormat('pt-BR', { day: 'numeric', month: 'long', timeZone: 'UTC' }).format(day)
  return `${weekday.charAt(0).toUpperCase()}${weekday.slice(1)}, ${dayAndMonth}`
}

/** Estado da jornada derivado de nextAction (a API decide; aqui só se nomeia). */
function resolveJourneyState(dashboard: DashboardData): string {
  if (dashboard.nextAction === 'PAUSE_OR_EXIT') return 'Em jornada'
  if (dashboard.nextAction === 'RESUME') {
    const lastLog = dashboard.workLogs[dashboard.workLogs.length - 1]
    return lastLog?.closeReason === 'LUNCH' ? 'Em almoço' : 'Em pausa'
  }
  return ''
}

function signedTone(minutes: number): FlapTone {
  if (minutes < 0) return 'negative'
  if (minutes > 0) return 'positive'
  return 'neutral'
}

interface FlapColumnProps { label: string; value: string | null; tone?: FlapTone; children?: ReactNode }

function FlapColumn({ label, value, tone = 'neutral', children }: FlapColumnProps) {
  return (
    <article className={styles.flapColumn}>
      <h2 className={styles.flapLabel}>{label}</h2>
      {value ? <FlapNumber value={value} tone={tone} /> : <span className={styles.flapEmpty}>{EMPTY_TIME}</span>}
      {children}
    </article>
  )
}

function DashboardPage() {
  const {
    dashboard,
    isLoading,
    isSubmitting,
    error,
    message,
    registerEntry,
    registerPause,
    registerLunch,
    registerResume,
    registerExit,
    saveDailyWorkload,
  } = useDashboard()
  const week = useHistory(getCurrentWeekRange())
  const {
    register: registerField,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<WorkloadFormValues>()

  useEffect(() => {
    if (dashboard) {
      reset({
        standardEntryTime: formatTimeInput(dashboard.standardEntryTime),
        standardExitTime: formatTimeInput(dashboard.standardExitTime),
      })
    }
  }, [dashboard, reset])

  const onSubmitWorkload = async (values: WorkloadFormValues) => {
    if (!dashboard) return
    await saveDailyWorkload({
      standardEntryTime: values.standardEntryTime,
      standardExitTime: values.standardExitTime,
      lunchEnabled: Boolean(dashboard.lunchEnabled),
      lunchDurationMinutes: Number(dashboard.lunchDurationMinutes ?? 60),
      workDays: normalizeWorkDays(dashboard.workDays),
    })
  }

  if (isLoading) {
    return (
      <MainLayout>
        <main className={ui.centered}><p>Carregando painel...</p></main>
      </MainLayout>
    )
  }

  if (!dashboard) {
    return (
      <MainLayout>
        <main className={ui.centered}>
          <p className={ui.error} role="alert">{error || 'Não foi possível carregar o painel.'}</p>
        </main>
      </MainLayout>
    )
  }

  const nextAction = dashboard.nextAction
  const showLunchAction = dashboard.lunchEnabled === true
  const scheduleConfigured = dashboard.scheduleConfigured === true
  const journeyState = scheduleConfigured ? resolveJourneyState(dashboard) : ''
  const balanceToday = dashboard.balanceMinutesToday ?? 0
  const hourBank = dashboard.hourBankMinutes ?? 0
  const boardValue = (value: string | null) => (scheduleConfigured ? value : null)

  return (
    <MainLayout>
      <main className={ui.page}>
        <header className={ui.pageHeader}>
          <div>
            <h1 className={ui.pageTitle}>{formatDayTitle(dashboard.date)}</h1>
            <p className={ui.pageSubtitle}>
              {scheduleConfigured ? (
                <>
                  {journeyState || 'Sem jornada aberta'} · carga de{' '}
                  <span className={ui.duration}>{formatWorkload(dashboard.dailyWorkloadMinutes)}</span>
                </>
              ) : 'Jornada não configurada'}
            </p>
          </div>

          {scheduleConfigured && (
            <div className={styles.actions}>
              {nextAction === 'ENTRY' && (
                <button className={`${ui.buttonPrimary} ${styles.mainAction}`} type="button" onClick={registerEntry} disabled={isSubmitting}>
                  {isSubmitting ? 'Registrando...' : 'Registrar entrada'}
                </button>
              )}
              {nextAction === 'PAUSE_OR_EXIT' && (
                <>
                  <button className={ui.button} type="button" onClick={registerPause} disabled={isSubmitting}>
                    Pausar
                  </button>
                  {showLunchAction && (
                    <button className={ui.button} type="button" onClick={registerLunch} disabled={isSubmitting}>
                      Almoço
                    </button>
                  )}
                  <button className={`${ui.buttonPrimary} ${styles.mainAction}`} type="button" onClick={registerExit} disabled={isSubmitting}>
                    {isSubmitting ? 'Registrando...' : 'Registrar saída'}
                  </button>
                </>
              )}
              {nextAction === 'RESUME' && (
                <button className={`${ui.buttonPrimary} ${styles.mainAction}`} type="button" onClick={registerResume} disabled={isSubmitting}>
                  {isSubmitting ? 'Registrando...' : 'Retomar'}
                </button>
              )}
            </div>
          )}
        </header>

        {!scheduleConfigured && (
          <section className={ui.alert} role="alert">
            <p className={styles.noticeText}>
              Sua jornada de trabalho ainda não foi configurada. Defina horários,
              dias de trabalho e almoço para começar a usar o sistema.
            </p>
            <Link to="/settings/schedule">Configurar jornada</Link>
          </section>
        )}

        {dashboard.holiday && (
          <section className={ui.notice} role="status">
            <p className={styles.noticeText}>
              <strong>{dashboard.holiday.name}</strong>{' '}
              <span>{holidayNotice(dashboard.holiday)}</span>
            </p>
          </section>
        )}

        <section className={styles.board} aria-label="Resumo do dia">
          <FlapColumn
            label="Saída prevista"
            value={boardValue(dashboard.expectedExitAt ? formatInstantTime(dashboard.expectedExitAt) : null)}
          >
            {journeyState && (
              <p className={styles.journeyState}>
                {journeyState === 'Em jornada' && <span aria-hidden="true">● </span>}
                {journeyState}
              </p>
            )}
          </FlapColumn>
          <FlapColumn label="Horas hoje" value={boardValue(formatWorkload(dashboard.workedMinutesToday ?? 0))} />
          <FlapColumn label="Tempo em pausa" value={boardValue(formatWorkload(dashboard.pausedMinutesToday ?? 0))} />
          <FlapColumn
            label="Saldo do dia"
            value={boardValue(formatSignedDuration(balanceToday))}
            tone={balanceToday < 0 ? 'negative' : 'neutral'}
          />
          <FlapColumn label="Banco de horas" value={boardValue(formatSignedDuration(hourBank))} tone={signedTone(hourBank)} />
        </section>

        {(error || message) && (
          <p className={`${error ? ui.error : ui.success} ${styles.feedback}`} role={error ? 'alert' : 'status'}>
            {error || message}
          </p>
        )}

        <div className={styles.columns}>
          <section className={ui.panel} aria-labelledby="records-title">
            <div className={ui.panelHeader}>
              <h2 id="records-title" className={ui.panelTitle}>Registros de hoje</h2>
              <span className={ui.muted}>
                {dashboard.workLogs.length} {dashboard.workLogs.length === 1 ? 'registro' : 'registros'}
              </span>
            </div>
            {dashboard.workLogs.length === 0 ? (
              <p className={ui.empty}>Nenhum horário registrado hoje.</p>
            ) : (
              <div className={ui.tableWrap}>
                <table className={ui.table}>
                  <thead>
                    <tr>
                      <th scope="col">Entrada</th>
                      <th scope="col">Saída</th>
                      <th scope="col">Status</th>
                    </tr>
                  </thead>
                  <tbody>
                    {dashboard.workLogs.map((workLog) => (
                      <tr key={workLog.id}>
                        <td className={ui.time}>{formatInstantTime(workLog.entryAt)}</td>
                        <td className={workLog.exitAt ? ui.time : `${ui.time} ${ui.waiting}`}>
                          {workLog.exitAt ? formatInstantTime(workLog.exitAt) : EMPTY_TIME}
                        </td>
                        <td>
                          <span className={workLog.exitAt ? ui.status : ui.statusOpen}>
                            {resolveStatusLabel(workLog)}
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <section className={ui.panel} aria-labelledby="schedule-title">
            <div className={ui.panelHeader}>
              <div>
                <h2 id="schedule-title" className={ui.panelTitle}>Horário padrão</h2>
                {scheduleConfigured && (
                  <p className={ui.panelSubtitle}>
                    Carga atual: <span className={ui.duration}>{formatWorkload(dashboard.dailyWorkloadMinutes)}</span>
                  </p>
                )}
              </div>
              <Link to="/settings/schedule">
                {scheduleConfigured ? 'Editar jornada completa' : 'Configurar jornada'}
              </Link>
            </div>
            {scheduleConfigured ? (
              <form className={ui.form} onSubmit={handleSubmit(onSubmitWorkload)}>
                <div className={ui.fieldRow}>
                  <label className={ui.field} htmlFor="standardEntryTime">
                    <span className={ui.label}>Entrada</span>
                    <input
                      id="standardEntryTime"
                      type="time"
                      className={errors.standardEntryTime ? `${ui.input} ${ui.inputError}` : ui.input}
                      disabled={isSubmitting}
                      {...registerField('standardEntryTime', { required: 'Informe o horário de entrada.' })}
                    />
                  </label>
                  <label className={ui.field} htmlFor="standardExitTime">
                    <span className={ui.label}>Saída</span>
                    <input
                      id="standardExitTime"
                      type="time"
                      className={errors.standardExitTime ? `${ui.input} ${ui.inputError}` : ui.input}
                      disabled={isSubmitting}
                      {...registerField('standardExitTime', { required: 'Informe o horário de saída.' })}
                    />
                  </label>
                </div>
                {(errors.standardEntryTime || errors.standardExitTime) && (
                  <p className={ui.fieldError}>
                    {errors.standardEntryTime?.message || errors.standardExitTime?.message}
                  </p>
                )}
                <div className={ui.formActions}>
                  <button className={ui.button} type="submit" disabled={isSubmitting}>Salvar</button>
                </div>
              </form>
            ) : (
              <p className={ui.empty}>
                Configure sua jornada completa para definir horários, dias de trabalho e almoço.
              </p>
            )}
          </section>
        </div>
        <section className={`${ui.panel} ${styles.week}`} aria-labelledby="week-title">
          <div className={ui.panelHeader}>
            <h2 id="week-title" className={ui.panelTitle}>Cartão da semana</h2>
            <span className={ui.panelSubtitle}>Segunda a domingo</span>
          </div>
          {week.isLoading ? (
            <p className={ui.empty}>Carregando semana...</p>
          ) : week.error || !week.history ? (
            <p className={ui.error}>Não foi possível carregar o cartão da semana.</p>
          ) : week.history.days.length === 0 ? (
            <p className={ui.empty}>Nenhum dia registrado nesta semana.</p>
          ) : (
            <TimeCardTable days={week.history.days} />
          )}
        </section>
      </main>
    </MainLayout>
  )
}

export default DashboardPage
