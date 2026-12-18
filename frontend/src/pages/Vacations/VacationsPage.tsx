import { useForm } from 'react-hook-form'
import MainLayout from '../../layouts/MainLayout'
import { useAuth } from '../../hooks/useAuth'
import { useVacations } from '../../hooks/useVacations'
import { formatShortDate } from '../../utils/formatTime'
import type { VacationStatus } from '../../types/api'
import ui from '../../styles/ui.module.css'

const STATUS_LABELS: Record<VacationStatus, string> = {
  PENDING: 'Pendente', APPROVED: 'Aprovada', REJECTED: 'Rejeitada', CANCELLED: 'Cancelada',
}

interface FormValues { startDate: string; endDate: string; note: string }

function VacationsPage() {
  const { canManageUsers } = useAuth()
  const { own, pending, isLoading, isSubmitting, error, message, create, approve, reject, cancel } = useVacations(canManageUsers)
  const { register, handleSubmit, reset, getValues, formState: { errors } } = useForm<FormValues>()
  const today = new Date().toLocaleDateString('sv-SE')

  const onSubmit = async (values: FormValues) => {
    const note = values.note.trim()
    if (await create({ startDate: values.startDate, endDate: values.endDate, ...(note ? { note } : {}) })) reset()
  }

  return (
    <MainLayout>
      <main className={ui.page}>
        <header className={ui.pageHeader}>
          <div>
            <h1 className={ui.pageTitle}>Férias</h1>
            <p className={ui.pageSubtitle}>Solicite um período; depois de aprovado, os dias não têm carga de trabalho nem contam como falta.</p>
          </div>
        </header>

        <div className={ui.stack}>
          {error && <p className={ui.alert} role="alert">{error}</p>}
          {message && <p className={ui.success} role="status">{message}</p>}

          <section className={ui.panel} aria-labelledby="new-vacation">
            <h2 id="new-vacation" className={ui.panelTitle}>Solicitar férias</h2>
            <form onSubmit={handleSubmit(onSubmit)}>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="vacation-start">Início</label>
                <input
                  id="vacation-start" type="date" min={today} disabled={isSubmitting}
                  className={errors.startDate ? `${ui.input} ${ui.inputError}` : ui.input}
                  {...register('startDate', { required: 'Informe a data inicial.' })}
                />
                {errors.startDate && <p className={ui.fieldError}>{errors.startDate.message}</p>}
              </div>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="vacation-end">Fim</label>
                <input
                  id="vacation-end" type="date" min={today} disabled={isSubmitting}
                  className={errors.endDate ? `${ui.input} ${ui.inputError}` : ui.input}
                  {...register('endDate', {
                    required: 'Informe a data final.',
                    validate: (value) => value >= getValues('startDate') || 'A data final não pode ser anterior ao início.',
                  })}
                />
                {errors.endDate && <p className={ui.fieldError}>{errors.endDate.message}</p>}
              </div>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="vacation-note">Observação (opcional)</label>
                <textarea id="vacation-note" maxLength={500} disabled={isSubmitting} className={ui.input} {...register('note')} />
              </div>
              <button type="submit" className={ui.buttonPrimary} disabled={isSubmitting}>Solicitar férias</button>
            </form>
          </section>

          {canManageUsers && (
            <section className={ui.panel} aria-labelledby="pending-vacations">
              <h2 id="pending-vacations" className={ui.panelTitle}>Pendentes da equipe</h2>
              {pending.length === 0 ? <p className={ui.empty}>Nenhuma solicitação de férias pendente.</p> : (
                <div className={ui.tableWrap}>
                  <table className={ui.table}>
                    <thead><tr>
                      <th scope="col">Colaborador</th><th scope="col">Período</th><th scope="col">Observação</th><th scope="col">Ações</th>
                    </tr></thead>
                    <tbody>
                      {pending.map((item) => (
                        <tr key={item.id}>
                          <td>{item.userName}</td>
                          <td>{formatShortDate(item.startDate)} a {formatShortDate(item.endDate)}</td>
                          <td>{item.note ?? '—'}</td>
                          <td className={ui.formActions}>
                            <button type="button" className={ui.buttonPrimary} disabled={isSubmitting} onClick={() => void approve(item.id)}>Aprovar</button>
                            <button type="button" className={ui.buttonDanger} disabled={isSubmitting} onClick={() => void reject(item.id)}>Rejeitar</button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          )}

          <section className={ui.panel} aria-labelledby="own-vacations">
            <h2 id="own-vacations" className={ui.panelTitle}>Minhas férias</h2>
            {isLoading ? <p className={ui.muted}>Carregando...</p> : own.length === 0 ? (
              <p className={ui.empty}>Você ainda não solicitou férias.</p>
            ) : (
              <div className={ui.tableWrap}>
                <table className={ui.table}>
                  <thead><tr>
                    <th scope="col">Período</th><th scope="col">Observação</th><th scope="col">Situação</th><th scope="col">Ações</th>
                  </tr></thead>
                  <tbody>
                    {own.map((item) => (
                      <tr key={item.id}>
                        <td>{formatShortDate(item.startDate)} a {formatShortDate(item.endDate)}</td>
                        <td>{item.note ?? '—'}{item.decisionNote && <span className={ui.muted}> — {item.decisionNote}</span>}</td>
                        <td>{STATUS_LABELS[item.status]}</td>
                        <td>
                          {(item.status === 'PENDING' || item.status === 'APPROVED') && item.startDate > today && (
                            <button type="button" className={ui.buttonDanger} disabled={isSubmitting} onClick={() => void cancel(item.id)}>Cancelar</button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </div>
      </main>
    </MainLayout>
  )
}

export default VacationsPage
