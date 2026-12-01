import styles from './WorkDaysField.module.css'
import { WEEK_DAYS } from '../../utils/workDays'
import type { WorkDay } from '../../types/api'

interface WorkDaysFieldProps {
  selectedDays?: WorkDay[]
  onChange: (days: WorkDay[]) => void
  disabled?: boolean
  idPrefix?: string
}

const DAY_INITIALS: Record<WorkDay, string> = {
  SUNDAY: 'D',
  MONDAY: 'S',
  TUESDAY: 'T',
  WEDNESDAY: 'Q',
  THURSDAY: 'Q',
  FRIDAY: 'S',
  SATURDAY: 'S',
}

// Week shown Sunday first (D S T Q Q S S), as on a Brazilian calendar.
const DISPLAY_DAYS = [
  ...WEEK_DAYS.filter((day) => day.value === 'SUNDAY'),
  ...WEEK_DAYS.filter((day) => day.value !== 'SUNDAY'),
]

function WorkDaysField({ selectedDays = [], onChange, disabled = false, idPrefix = 'workDay' }: WorkDaysFieldProps) {
  const toggleDay = (dayValue: WorkDay) => {
    const isSelected = selectedDays.includes(dayValue)
    if (isSelected) {
      onChange(selectedDays.filter((day) => day !== dayValue))
      return
    }
    onChange([...selectedDays, dayValue])
  }

  return (
    <fieldset className={styles.fieldset} disabled={disabled}>
      <legend className={styles.legend}>Dias de trabalho</legend>
      <p className={styles.hint}>Selecione os dias em que a jornada é esperada.</p>
      <div className={styles.grid} role="group" aria-label="Dias de trabalho">
        {DISPLAY_DAYS.map((day) => {
          const inputId = `${idPrefix}-${day.value}`
          return (
            <label key={day.value} className={styles.day} htmlFor={inputId} title={day.label}>
              <input
                id={inputId}
                className={styles.input}
                type="checkbox"
                aria-label={day.label}
                checked={selectedDays.includes(day.value)}
                disabled={disabled}
                onChange={() => toggleDay(day.value)}
              />
              <span className={styles.chip} aria-hidden="true">{DAY_INITIALS[day.value]}</span>
            </label>
          )
        })}
      </div>
    </fieldset>
  )
}

export default WorkDaysField
