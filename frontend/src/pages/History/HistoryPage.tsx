import { useForm } from 'react-hook-form'
import MainLayout from '../../layouts/MainLayout'
import { useHistory } from '../../hooks/useHistory'
import Pagination from '../../components/Pagination/Pagination'
import TimeCardTable from '../../components/TimeCardTable/TimeCardTable'
import { formatSignedDuration, formatWorkload } from '../../utils/formatTime'
import ui from '../../styles/ui.module.css'
import styles from './HistoryPage.module.css'

interface HistoryFormValues { startDate: string; endDate: string }

function HistoryPage() {
  const {
    history,
    startDate,
    endDate,
    isLoading,
    isExporting,
    error,
    exportError,
    loadHistory,
    exportHistory,
  } = useHistory()
  const { register, handleSubmit, formState: { errors } } = useForm<HistoryFormValues>({
    defaultValues: { startDate, endDate },
  })

  const onSubmit = async ({ startDate: nextStartDate, endDate: nextEndDate }: HistoryFormValues) => {
    await loadHistory(nextStartDate, nextEndDate)
  }

  const changePage = async (offset: number) => {
    await loadHistory(startDate, endDate, offset)
  }

  const validatePeriod = (start: string, end: string): true | string => {
    if (!start || !end) {
      return true
    }
    const startTime = new Date(`${start}T00:00:00`)
    const endTime = new Date(`${end}T00:00:00`)
    if (Number.isNaN(startTime.getTime()) || Number.isNaN(endTime.getTime())) {
      return 'Informe datas válidas.'
    }
    if (startTime > endTime) {
      return 'A data inicial deve ser menor ou igual à data final.'
    }
    return true
  }

  const busy = isLoading || isExporting
  const periodError = errors.startDate?.message || errors.endDate?.message
  const dayCount = history ? history.pagination?.total ?? history.days.length : 0

  return (
    <MainLayout>
      <main className={ui.page}>
        <header className={ui.pageHeader}>
          <div>
            <h1 className={ui.pageTitle}>Histórico</h1>
            <p className={ui.pageSubtitle}>Consulte os dias trabalhados por período.</p>
          </div>
          <div className={ui.headerActions}>
            <button
              type="button"
              className={ui.button}
              disabled={busy || !history}
              onClick={() => exportHistory('xlsx')}
            >
              {isExporting ? 'Exportando...' : 'Exportar Excel'}
            </button>
            <button
              type="button"
              className={ui.button}
              disabled={busy || !history}
              onClick={() => exportHistory('pdf')}
            >
              {isExporting ? 'Exportando...' : 'Exportar PDF'}
            </button>
          </div>
        </header>

        <div className={ui.stack}>
          <section className={ui.panel} aria-label="Filtro de período">
            <form className={styles.filterForm} onSubmit={handleSubmit(onSubmit)}>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="startDate">Data inicial</label>
                <input
                  id="startDate"
                  type="date"
                  className={errors.startDate ? `${ui.input} ${ui.inputError}` : ui.input}
                  disabled={busy}
                  {...register('startDate', {
                    required: 'Informe a data inicial.',
                    validate: (value, formValues) => validatePeriod(value, formValues.endDate),
                  })}
                />
              </div>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="endDate">Data final</label>
                <input
                  id="endDate"
                  type="date"
                  className={errors.endDate ? `${ui.input} ${ui.inputError}` : ui.input}
                  disabled={busy}
                  {...register('endDate', {
                    required: 'Informe a data final.',
                    validate: (value, formValues) => validatePeriod(formValues.startDate, value),
                  })}
                />
              </div>
              <button type="submit" className={ui.buttonPrimary} disabled={busy}>
                {isLoading ? 'Carregando...' : 'Filtrar'}
              </button>
            </form>
            {periodError && <p className={`${ui.fieldError} ${styles.periodError}`}>{periodError}</p>}
          </section>

          {(error || exportError) && (
            <p className={ui.alert} role="alert">{error || exportError}</p>
          )}

          {isLoading && !history && (
            <p className={ui.muted}>Carregando histórico...</p>
          )}

          {history && (
            <>
              <section className={`${ui.panel} ${styles.summary}`} aria-label="Resumo do período">
                <div className={styles.summaryItem}>
                  <h2 className={styles.summaryLabel}>Horas trabalhadas</h2>
                  <p className={`${ui.duration} ${styles.summaryValue}`}>{formatWorkload(history.totalWorkedMinutes)}</p>
                </div>
                <div className={styles.summaryItem}>
                  <h2 className={styles.summaryLabel}>Saldo do período</h2>
                  <p className={`${ui.duration} ${styles.summaryValue} ${history.totalBalanceMinutes < 0 ? ui.late : ''}`}>
                    {formatSignedDuration(history.totalBalanceMinutes)}
                  </p>
                </div>
                <div className={styles.summaryItem}>
                  <h2 className={styles.summaryLabel}>Banco acumulado</h2>
                  <p className={`${ui.duration} ${styles.summaryValue} ${history.hourBankMinutes < 0 ? ui.late : ''}`}>
                    {formatSignedDuration(history.hourBankMinutes)}
                  </p>
                </div>
                <div className={styles.summaryItem}>
                  <h2 className={styles.summaryLabel}>Dias trabalhados</h2>
                  <p className={styles.summaryValue}>{history.workedDayTotals.total}</p>
                  <p className={`${ui.muted} ${styles.summaryDetail}`}>
                    {history.workedDayTotals.inSchedule} na jornada · {history.workedDayTotals.outsideSchedule} fora da jornada
                  </p>
                </div>
              </section>

              <section className={ui.panel} aria-labelledby="history-title">
                <div className={ui.panelHeader}>
                  <h2 id="history-title" className={ui.panelTitle}>Dias do período</h2>
                  <span className={ui.panelSubtitle}>{dayCount} {dayCount === 1 ? 'dia' : 'dias'}</span>
                </div>

                {history.days.length === 0 ? (
                  <p className={ui.empty}>Nenhum registro encontrado no período.</p>
                ) : (
                  <TimeCardTable days={history.days} />
                )}
                <Pagination pagination={history.pagination} disabled={busy} onPageChange={(offset) => void changePage(offset)} />
              </section>
            </>
          )}
        </div>
      </main>
    </MainLayout>
  )
}

export default HistoryPage
