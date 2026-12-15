import { useState } from 'react'
import { useForm } from 'react-hook-form'
import MainLayout from '../../layouts/MainLayout'
import { useAuth } from '../../hooks/useAuth'
import { useJustifications } from '../../hooks/useJustifications'
import { formatShortDate, formatWorkload } from '../../utils/formatTime'
import type { Justification, JustificationStatus } from '../../types/api'
import ui from '../../styles/ui.module.css'

const STATUS_LABELS: Record<JustificationStatus, string> = { PENDING: 'Pendente', APPROVED: 'Aprovada', REJECTED: 'Rejeitada' }

interface FormValues { date: string; text: string; requestedMinutes: number }

function PendingRow({ item, busy, onApprove, onReject }: {
  item: Justification; busy: boolean
  onApprove: (minutes: number) => void; onReject: () => void
}) {
  const [minutes, setMinutes] = useState(item.requestedMinutes)
  return (
    <tr>
      <td>{item.userName}</td>
      <td>{formatShortDate(item.date)}</td>
      <td>{item.text}</td>
      <td className={ui.duration}>{formatWorkload(item.requestedMinutes)}</td>
      <td>
        <label className={ui.label} htmlFor={`approved-${item.id}`}>Minutos a abonar</label>
        <input
          id={`approved-${item.id}`} type="number" min={1} className={ui.input} value={minutes} disabled={busy}
          onChange={(event) => setMinutes(Number(event.target.value))}
        />
      </td>
      <td className={ui.formActions}>
        <button type="button" className={ui.buttonPrimary} disabled={busy || minutes < 1} onClick={() => onApprove(minutes)}>Aprovar</button>
        <button type="button" className={ui.buttonDanger} disabled={busy} onClick={onReject}>Rejeitar</button>
      </td>
    </tr>
  )
}

function JustificationsPage() {
  const { canManageUsers } = useAuth()
  const { own, pending, isLoading, isSubmitting, error, message, create, approve, reject } = useJustifications(canManageUsers)
  const { register, handleSubmit, reset, formState: { errors } } = useForm<FormValues>()
  const today = new Date().toLocaleDateString('sv-SE')

  const onSubmit = async (values: FormValues) => {
    if (await create({ date: values.date, text: values.text.trim(), requestedMinutes: Number(values.requestedMinutes) })) reset()
  }

  return (
    <MainLayout>
      <main className={ui.page}>
        <header className={ui.pageHeader}>
          <div>
            <h1 className={ui.pageTitle}>Justificativas</h1>
            <p className={ui.pageSubtitle}>Peça o abono de minutos de um dia; o gestor aprova ou ajusta o valor.</p>
          </div>
        </header>

        <div className={ui.stack}>
          {error && <p className={ui.alert} role="alert">{error}</p>}
          {message && <p className={ui.success} role="status">{message}</p>}

          <section className={ui.panel} aria-labelledby="new-justification">
            <h2 id="new-justification" className={ui.panelTitle}>Nova justificativa</h2>
            <form onSubmit={handleSubmit(onSubmit)}>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="justification-date">Data</label>
                <input
                  id="justification-date" type="date" max={today} disabled={isSubmitting}
                  className={errors.date ? `${ui.input} ${ui.inputError}` : ui.input}
                  {...register('date', { required: 'Informe a data.' })}
                />
                {errors.date && <p className={ui.fieldError}>{errors.date.message}</p>}
              </div>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="justification-minutes">Minutos a abonar</label>
                <input
                  id="justification-minutes" type="number" min={1} disabled={isSubmitting}
                  className={errors.requestedMinutes ? `${ui.input} ${ui.inputError}` : ui.input}
                  {...register('requestedMinutes', { required: 'Informe os minutos.', min: { value: 1, message: 'Informe ao menos 1 minuto.' } })}
                />
                {errors.requestedMinutes && <p className={ui.fieldError}>{errors.requestedMinutes.message}</p>}
              </div>
              <div className={ui.field}>
                <label className={ui.label} htmlFor="justification-text">Motivo</label>
                <textarea
                  id="justification-text" maxLength={500} disabled={isSubmitting}
                  className={errors.text ? `${ui.input} ${ui.inputError}` : ui.input}
                  {...register('text', { required: 'Informe o motivo.', validate: (value) => value.trim() !== '' || 'Informe o motivo.' })}
                />
                {errors.text && <p className={ui.fieldError}>{errors.text.message}</p>}
              </div>
              <button type="submit" className={ui.buttonPrimary} disabled={isSubmitting}>Enviar justificativa</button>
            </form>
          </section>

          {canManageUsers && (
            <section className={ui.panel} aria-labelledby="pending-justifications">
              <h2 id="pending-justifications" className={ui.panelTitle}>Pendentes da equipe</h2>
              {pending.length === 0 ? <p className={ui.empty}>Nenhuma justificativa pendente.</p> : (
                <div className={ui.tableWrap}>
                  <table className={ui.table}>
                    <thead><tr>
                      <th scope="col">Colaborador</th><th scope="col">Dia</th><th scope="col">Motivo</th>
                      <th scope="col">Pedido</th><th scope="col">Abono</th><th scope="col">Ações</th>
                    </tr></thead>
                    <tbody>
                      {pending.map((item) => (
                        <PendingRow
                          key={item.id} item={item} busy={isSubmitting}
                          onApprove={(minutes) => void approve(item.id, minutes)} onReject={() => void reject(item.id)}
                        />
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          )}

          <section className={ui.panel} aria-labelledby="own-justifications">
            <h2 id="own-justifications" className={ui.panelTitle}>Minhas justificativas</h2>
            {isLoading ? <p className={ui.muted}>Carregando...</p> : own.length === 0 ? (
              <p className={ui.empty}>Você ainda não enviou justificativas.</p>
            ) : (
              <div className={ui.tableWrap}>
                <table className={ui.table}>
                  <thead><tr>
                    <th scope="col">Dia</th><th scope="col">Motivo</th><th scope="col">Pedido</th>
                    <th scope="col">Abonado</th><th scope="col">Situação</th>
                  </tr></thead>
                  <tbody>
                    {own.map((item) => (
                      <tr key={item.id}>
                        <td>{formatShortDate(item.date)}</td>
                        <td>{item.text}{item.decisionNote && <span className={ui.muted}> — {item.decisionNote}</span>}</td>
                        <td className={ui.duration}>{formatWorkload(item.requestedMinutes)}</td>
                        <td className={ui.duration}>{item.approvedMinutes == null ? '—' : formatWorkload(item.approvedMinutes)}</td>
                        <td>{STATUS_LABELS[item.status]}</td>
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

export default JustificationsPage
