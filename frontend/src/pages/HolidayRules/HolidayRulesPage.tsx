import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import MainLayout from '../../layouts/MainLayout'
import * as holidayService from '../../services/holidayService'
import { getErrorMessage } from '../../utils/errorMessage'
import { formatShortDate } from '../../utils/formatTime'
import type { HolidayRule } from '../../types/api'
import ui from '../../styles/ui.module.css'
import styles from './HolidayRulesPage.module.css'

function formatMoment(value: string): string {
  return new Intl.DateTimeFormat('pt-BR', {
    timeZone: 'America/Sao_Paulo', day: '2-digit', month: '2-digit', year: 'numeric',
    hour: '2-digit', minute: '2-digit',
  }).format(new Date(value))
}

function HolidayRulesPage() {
  const [rules, setRules] = useState<HolidayRule[]>([])
  const [loading, setLoading] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')

  const load = useCallback(async () => {
    setLoading(true); setError('')
    try {
      const response = await holidayService.listHolidayRules()
      if (!response.success || !response.data) throw new Error(response.message)
      setRules(response.data)
    } catch (requestError) {
      setRules([]); setError(await getErrorMessage(requestError, 'Não foi possível carregar as regras.'))
    } finally { setLoading(false) }
  }, [])
  useEffect(() => { void load() }, [load])

  const remove = async (rule: HolidayRule) => {
    if (!window.confirm(`Remover a regra de "${rule.holidayName}"? O feriado volta ao comportamento padrão.`)) return
    setSubmitting(true); setError(''); setMessage('')
    try {
      const response = await holidayService.deleteHolidayRule(rule.id)
      if (!response.success) throw new Error(response.message)
      setMessage('Regra removida. Recalcule o banco de horas dos usuários afetados.')
      await load()
    } catch (requestError) {
      setError(await getErrorMessage(requestError, 'Não foi possível remover a regra.'))
    } finally { setSubmitting(false) }
  }

  return <MainLayout><main className={ui.page}>
    <header className={ui.pageHeader}>
      <div>
        <h1 className={ui.pageTitle}>Regras de feriado</h1>
        <p className={ui.pageSubtitle}>Configurações da empresa sobre cada feriado e quem as aprovou.</p>
      </div>
      <div className={ui.headerActions}>
        <Link className={ui.button} to="/holidays">Voltar ao calendário</Link>
      </div>
    </header>

    <div className={ui.notice} role="note">
      <span>
        O banco de horas gravado não é recalculado automaticamente ao criar ou remover uma regra.{' '}
        <Link to="/settings/work-logs">Recalcule o banco de horas</Link> dos usuários afetados.
      </span>
    </div>

    <section className={ui.panel}>
      <div className={ui.panelHeader}>
        <div>
          <h2 className={ui.panelTitle}>Regras cadastradas</h2>
          <p className={ui.panelSubtitle}>Uma regra por usuário vence a regra da empresa para aquele feriado.</p>
        </div>
        {loading && <span className={ui.muted}>Carregando...</span>}
      </div>

      {(error || message) && <p className={`${error ? ui.error : ui.success} ${styles.feedback}`} role={error ? 'alert' : 'status'}>{error || message}</p>}
      {!loading && rules.length === 0 && <p className={ui.empty}>Nenhuma regra cadastrada.</p>}

      {rules.length > 0 && (
        <div className={ui.tableWrap}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th scope="col">Feriado</th>
                <th scope="col">Data</th>
                <th scope="col">Aplica a</th>
                <th scope="col">Folga</th>
                <th scope="col">Ajuste de data</th>
                <th scope="col">Observações</th>
                <th scope="col">Aprovado por</th>
                <th scope="col">Quando</th>
                <th scope="col"><span className={ui.visuallyHidden}>Ações</span></th>
              </tr>
            </thead>
            <tbody>
              {rules.map((rule) => (
                <tr key={rule.id}>
                  <td className={styles.holidayName}>{rule.holidayName}</td>
                  <td className={ui.duration}>{formatShortDate(rule.holidayDate)}</td>
                  <td>{rule.userName || <span className={ui.muted}>Toda a empresa</span>}</td>
                  <td>{rule.dayOff ? 'Sim' : 'Não'}</td>
                  <td>
                    {rule.observedDate && <span className={styles.adjustment}>Folga em {formatShortDate(rule.observedDate)}</span>}
                    {rule.bridgeDate && <span className={styles.adjustment}>Emenda em {formatShortDate(rule.bridgeDate)}</span>}
                    {!rule.observedDate && !rule.bridgeDate && <span className={ui.muted}>—</span>}
                  </td>
                  <td>{rule.notes || <span className={ui.muted}>—</span>}</td>
                  <td>{rule.createdByName}</td>
                  <td className={ui.duration}>{formatMoment(rule.updatedAt)}</td>
                  <td>
                    <button type="button" className={`${ui.buttonDanger} ${ui.buttonSmall}`} disabled={submitting} onClick={() => void remove(rule)}>
                      Remover
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  </main></MainLayout>
}

export default HolidayRulesPage
