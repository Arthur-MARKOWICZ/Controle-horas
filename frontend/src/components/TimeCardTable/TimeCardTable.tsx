import { formatInstantTime, formatShortDate, formatSignedDuration, formatWorkload } from '../../utils/formatTime'
import type { HistoryDay, HolidayDay } from '../../types/api'
import ui from '../../styles/ui.module.css'
import styles from './TimeCardTable.module.css'

const PENDING_TIME = '--:--'

function holidayLabel(holiday: HolidayDay): string {
  if (holiday.kind === 'VACATION') return 'Férias'
  if (holiday.kind === 'BRIDGE') return 'Emenda'
  if (holiday.kind === 'OBSERVED') return 'Folga transferida'
  return holiday.dayOff ? 'Feriado' : 'Feriado trabalhado normalmente'
}

function weekdayLabel(date: string): string {
  return new Date(`${date}T12:00:00`).toLocaleDateString('pt-BR', { weekday: 'short' }).replace('.', '')
}

/** Dia sem registro mostrado como motivo (feriado/folga) e não como falta: a API zera o saldo desses dias. */
function isDayOffWithoutLogs(day: HistoryDay): boolean {
  return day.workLogs.length === 0 && Boolean(day.holiday) && (day.holiday?.dayOff === true || day.balanceMinutes >= 0)
}

function HolidayMark({ holiday }: { holiday: HolidayDay }) {
  return (
    <span className={`${ui.muted} ${styles.dayNote}`} title={holiday.name}>
      {holidayLabel(holiday)}
    </span>
  )
}

/**
 * Cartão de ponto (DESIGN.md › Tabelas › Cartão da semana / Histórico): uma linha por dia,
 * pares Entrada/Saída em fonte mono, pausa, total e saldo. Usado no Painel e no Histórico.
 */
function TimeCardTable({ days }: { days: HistoryDay[] }) {
  const pairCount = Math.max(1, ...days.map((day) => day.workLogs.length))

  const renderTimes = (day: HistoryDay) => {
    if (day.workLogs.length === 0) {
      const span = pairCount * 2
      if (isDayOffWithoutLogs(day) && day.holiday) {
        return <td colSpan={span}><HolidayMark holiday={day.holiday} /></td>
      }
      if (day.balanceMinutes < 0) {
        return <td colSpan={span} className={`${ui.status} ${ui.late}`}>Falta</td>
      }
      // Sem registro e sem carga prevista: dia fora da escala de trabalho.
      return <td colSpan={span} className={ui.muted}>Fora da escala</td>
    }
    return Array.from({ length: pairCount }, (_, index) => {
      const log = day.workLogs[index]
      if (!log) {
        return [<td key={`${index}-entry`} />, <td key={`${index}-exit`} />]
      }
      return [
        <td key={`${index}-entry`} className={ui.time}>{formatInstantTime(log.entryAt)}</td>,
        <td key={`${index}-exit`} className={log.exitAt ? ui.time : `${ui.time} ${ui.waiting}`}>
          {log.exitAt ? formatInstantTime(log.exitAt) : PENDING_TIME}
        </td>,
      ]
    })
  }

  return (
    <div className={ui.tableWrap}>
      <table className={`${ui.table} ${styles.card}`}>
        <thead>
          <tr>
            <th scope="col">Dia</th>
            {Array.from({ length: pairCount }, (_, index) => [
              <th key={`${index}-entry`} scope="col">Entrada</th>,
              <th key={`${index}-exit`} scope="col">Saída</th>,
            ])}
            <th scope="col">Pausa</th>
            <th scope="col">Total</th>
            <th scope="col">Saldo</th>
          </tr>
        </thead>
        <tbody>
          {days.map((day) => (
            <tr key={day.date}>
              <th scope="row">
                <span className={styles.weekday}>{weekdayLabel(day.date)}</span>
                <span className={styles.date}>{formatShortDate(day.date)}</span>
                {day.holiday && !isDayOffWithoutLogs(day) && <HolidayMark holiday={day.holiday} />}
                {!day.isComplete && <span className={`${ui.statusOpen} ${styles.dayNote}`}>Em andamento</span>}
                {(day.creditedMinutes ?? 0) > 0 && <span className={`${ui.status} ${styles.dayNote}`}>Abonado {formatWorkload(day.creditedMinutes ?? 0)}</span>}
                {day.workedOnHoliday && <span className={`${ui.status} ${styles.dayNote}`}>Trabalhou no feriado</span>}
              </th>
              {renderTimes(day)}
              <td className={ui.duration}>{formatWorkload(day.pausedMinutes ?? 0)}</td>
              <td className={ui.duration}>{formatWorkload(day.workedMinutes)}</td>
              <td className={`${ui.duration} ${day.balanceMinutes < 0 ? ui.late : ''}`}>
                {formatSignedDuration(day.balanceMinutes)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

export default TimeCardTable
