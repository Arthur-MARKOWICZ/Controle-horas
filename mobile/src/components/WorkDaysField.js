import { Pressable, StyleSheet, View } from 'react-native'
import { useTheme } from '../contexts/ThemeContext'
import { WEEK_DAYS } from '../utils/workDays'
import { AppText } from './Ui'
import { fonts, radius, spacing } from '../styles/theme'

const DAY_INITIALS = { SUNDAY: 'D', MONDAY: 'S', TUESDAY: 'T', WEDNESDAY: 'Q', THURSDAY: 'Q', FRIDAY: 'S', SATURDAY: 'S' }
const DAY_NAMES = { SUNDAY: 'Domingo', MONDAY: 'Segunda', TUESDAY: 'Terça', WEDNESDAY: 'Quarta', THURSDAY: 'Quinta', FRIDAY: 'Sexta', SATURDAY: 'Sábado' }
// Semana começando no domingo (D S T Q Q S S), como no calendário brasileiro.
const DISPLAY_DAYS = [...WEEK_DAYS.filter((day) => day.value === 'SUNDAY'), ...WEEK_DAYS.filter((day) => day.value !== 'SUNDAY')]

export default function WorkDaysField({ selected, onChange, disabled }) {
  const { theme } = useTheme()
  const toggle = (day) => onChange(selected.includes(day) ? selected.filter((item) => item !== day) : [...selected, day])
  return (
    <View style={styles.field}>
      <AppText variant="strong">Dias de trabalho</AppText>
      <View style={styles.days} accessibilityLabel="Dias de trabalho">
        {DISPLAY_DAYS.map((day) => {
          const active = selected.includes(day.value)
          return (
            <Pressable key={day.value} disabled={disabled} onPress={() => toggle(day.value)}
              accessibilityRole="checkbox" accessibilityLabel={DAY_NAMES[day.value]} accessibilityState={{ checked: active, disabled: Boolean(disabled) }}
              style={[styles.day, { borderColor: active ? theme.primary : theme.lineStrong, backgroundColor: active ? theme.primary : theme.surface, opacity: disabled ? 0.5 : 1 }]}>
              <AppText style={[styles.dayText, { color: active ? theme.onPrimary : theme.ink }]}>{DAY_INITIALS[day.value]}</AppText>
            </Pressable>
          )
        })}
      </View>
    </View>
  )
}

const styles = StyleSheet.create({
  field: { gap: spacing.sm },
  days: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm },
  day: { width: 40, height: 40, alignItems: 'center', justifyContent: 'center', borderRadius: radius.control, borderWidth: 1 },
  dayText: { fontFamily: fonts.bold },
})
