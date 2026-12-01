import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import MainLayout from '../../layouts/MainLayout'
import WorkDaysField from '../../components/WorkDaysField/WorkDaysField'
import { useDashboard } from '../../hooks/useDashboard'
import { formatTimeInput, formatWorkload } from '../../utils/formatTime'
import { DEFAULT_WORK_DAYS, normalizeWorkDays } from '../../utils/workDays'
import ui from '../../styles/ui.module.css'
import styles from './ScheduleSettingsPage.module.css'

interface ScheduleFormValues {
  standardEntryTime: string
  standardExitTime: string
  lunchEnabled: boolean
  lunchDurationMinutes: number
  workStartDate: string
}

function ScheduleSettingsPage() {
  const {
    dashboard,
    isLoading,
    isSubmitting,
    error,
    message,
    saveDailyWorkload,
  } = useDashboard()
  const {
    register,
    handleSubmit,
    reset,
    watch,
    formState: { errors },
  } = useForm<ScheduleFormValues>()
  const [workDays, setWorkDays] = useState(DEFAULT_WORK_DAYS)
  const [workDaysError, setWorkDaysError] = useState('')

  const lunchEnabled = watch('lunchEnabled')

  useEffect(() => {
    if (!dashboard) {
      return
    }
    reset({
      standardEntryTime: formatTimeInput(dashboard.standardEntryTime),
      standardExitTime: formatTimeInput(dashboard.standardExitTime),
      lunchEnabled: dashboard.lunchEnabled ?? true,
      lunchDurationMinutes: dashboard.lunchDurationMinutes ?? 60,
      workStartDate: dashboard.workStartDate || '',
    })
    setWorkDays(normalizeWorkDays(dashboard.workDays))
  }, [dashboard, reset])

  const onSubmit = async (values: ScheduleFormValues) => {
    if (!Array.isArray(workDays) || workDays.length === 0) {
      setWorkDaysError('Selecione pelo menos um dia de trabalho.')
      return
    }
    const selectedWorkDays = normalizeWorkDays(workDays)
    setWorkDaysError('')
    await saveDailyWorkload({
      standardEntryTime: values.standardEntryTime,
      standardExitTime: values.standardExitTime,
      lunchEnabled: Boolean(values.lunchEnabled),
      lunchDurationMinutes: Number(values.lunchDurationMinutes),
      workDays: selectedWorkDays,
      workStartDate: values.workStartDate || null,
    })
  }

  if (isLoading) {
    return (
      <MainLayout>
        <main className={ui.centered}><p>Carregando jornada...</p></main>
      </MainLayout>
    )
  }

  if (!dashboard) {
    return (
      <MainLayout>
        <main className={ui.centered}>
          <p className={ui.error} role="alert">{error || 'Não foi possível carregar a jornada.'}</p>
        </main>
      </MainLayout>
    )
  }

  const fieldErrorMessage = errors.standardEntryTime?.message
    || errors.standardExitTime?.message
    || errors.lunchDurationMinutes?.message
    || workDaysError

  return (
    <MainLayout>
      <main className={`${ui.page} ${styles.page}`}>
        <header className={ui.pageHeader}>
          <div>
            <h1 className={ui.pageTitle}>Jornada</h1>
            <p className={ui.pageSubtitle}>
              Horários, almoço e dias úteis. Carga líquida atual:{' '}
              <span className={ui.duration}>{formatWorkload(dashboard.dailyWorkloadMinutes)}</span>.
            </p>
          </div>
        </header>

        <section className={ui.panel} aria-labelledby="schedule-title">
          <div className={ui.panelHeader}>
            <h2 id="schedule-title" className={ui.panelTitle}>Horário de trabalho</h2>
          </div>
          <form className={ui.form} onSubmit={handleSubmit(onSubmit)}>
            <div className={ui.fieldRow}>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="scheduleEntryTime">Entrada padrão</label>
                <input
                  id="scheduleEntryTime"
                  type="time"
                  className={`${ui.input} ${styles.timeInput} ${errors.standardEntryTime ? ui.inputError : ''}`}
                  aria-invalid={Boolean(errors.standardEntryTime)}
                  disabled={isSubmitting}
                  {...register('standardEntryTime', { required: 'Informe o horário de entrada.' })}
                />
              </div>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="scheduleExitTime">Saída padrão</label>
                <input
                  id="scheduleExitTime"
                  type="time"
                  className={`${ui.input} ${styles.timeInput} ${errors.standardExitTime ? ui.inputError : ''}`}
                  aria-invalid={Boolean(errors.standardExitTime)}
                  disabled={isSubmitting}
                  {...register('standardExitTime', { required: 'Informe o horário de saída.' })}
                />
              </div>
            </div>

            <div className={ui.fieldRow}>
              <div className={`${ui.field} ${styles.lunchToggle}`}>
                <label className={ui.checkbox} htmlFor="scheduleLunchEnabled">
                  <input
                    id="scheduleLunchEnabled"
                    type="checkbox"
                    disabled={isSubmitting}
                    {...register('lunchEnabled')}
                  />
                  Usar horário de almoço
                </label>
              </div>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="scheduleLunchDuration">Duração do almoço (minutos)</label>
                <input
                  id="scheduleLunchDuration"
                  type="number"
                  min="0"
                  max="240"
                  className={`${ui.input} ${styles.timeInput} ${errors.lunchDurationMinutes ? ui.inputError : ''}`}
                  aria-invalid={Boolean(errors.lunchDurationMinutes)}
                  disabled={isSubmitting || !lunchEnabled}
                  {...register('lunchDurationMinutes', {
                    required: lunchEnabled ? 'Informe a duração do almoço.' : false,
                    min: { value: 0, message: 'Mínimo de 0 minutos.' },
                    max: { value: 240, message: 'Máximo de 240 minutos.' },
                  })}
                />
              </div>
            </div>

            <div className={`${ui.field} ${styles.dateField}`}>
              <label className={ui.label} htmlFor="scheduleWorkStartDate">Data de início</label>
              <input
                id="scheduleWorkStartDate"
                type="date"
                className={ui.input}
                disabled={isSubmitting}
                {...register('workStartDate')}
              />
            </div>

            <WorkDaysField
              idPrefix="scheduleWorkDay"
              selectedDays={workDays}
              onChange={setWorkDays}
              disabled={isSubmitting}
            />

            {fieldErrorMessage && <p className={ui.fieldError}>{fieldErrorMessage}</p>}

            <div className={ui.formActions}>
              <button type="submit" className={`${ui.button} ${ui.buttonPrimary}`} disabled={isSubmitting}>
                {isSubmitting ? 'Salvando...' : 'Salvar jornada'}
              </button>
              {(error || message) && (
                <p className={error ? ui.error : ui.success} role={error ? 'alert' : 'status'}>
                  {error || message}
                </p>
              )}
            </div>
          </form>
        </section>
      </main>
    </MainLayout>
  )
}

export default ScheduleSettingsPage
