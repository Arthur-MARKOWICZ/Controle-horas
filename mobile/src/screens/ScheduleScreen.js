import { useCallback, useEffect, useState } from 'react'
import { StyleSheet, Switch, View } from 'react-native'
import { useFocusEffect } from '@react-navigation/native'
import { Controller, useForm } from 'react-hook-form'
import WorkDaysField from '../components/WorkDaysField'
import { AppText, Button, Card, Field, Loading, Notice, Title } from '../components/Ui'
import { Screen } from '../components/Screen'
import { getTodayDashboard, updateDailyWorkload } from '../services/dashboardService'
import { errorMessage } from '../utils/errorMessage'
import { DEFAULT_WORK_DAYS } from '../utils/workDays'
import { useTheme } from '../contexts/ThemeContext'
import { spacing } from '../styles/theme'

export default function ScheduleScreen() {
  const { theme } = useTheme(); const [dashboard, setDashboard] = useState(null); const [days, setDays] = useState(DEFAULT_WORK_DAYS); const [error, setError] = useState(''); const [message, setMessage] = useState(''); const [loading, setLoading] = useState(true); const [saving, setSaving] = useState(false)
  const { control, handleSubmit, reset, watch, formState: { errors } } = useForm(); const lunchEnabled = watch('lunchEnabled')
  const load = useCallback(async () => { try { setLoading(true); const response = await getTodayDashboard(); const item = response.data; setDashboard(item); reset({ standardEntryTime: item.standardEntryTime?.slice(0, 5) || '', standardExitTime: item.standardExitTime?.slice(0, 5) || '', lunchEnabled: item.lunchEnabled ?? true, lunchDurationMinutes: String(item.lunchDurationMinutes ?? 60), workStartDate: item.workStartDate || '' }); setDays(item.workDays || DEFAULT_WORK_DAYS) } catch (err) { setError(errorMessage(err)) } finally { setLoading(false) } }, [reset])
  useFocusEffect(useCallback(() => { load() }, [load]))
  const save = async (values) => { if (!days.length) return setError('Selecione pelo menos um dia de trabalho.'); try { setSaving(true); setError(''); setMessage(''); await updateDailyWorkload({ ...values, lunchEnabled: Boolean(values.lunchEnabled), lunchDurationMinutes: Number(values.lunchDurationMinutes), workDays: days, workStartDate: values.workStartDate || null }); setMessage('Jornada atualizada com sucesso.'); await load() } catch (err) { setError(errorMessage(err)) } finally { setSaving(false) } }
  if (loading && !dashboard) return <Loading />
  return (
    <Screen>
      <Title subtitle="Horários, almoço e dias úteis.">Jornada</Title>
      <Card>
        <View style={styles.form}>
          <AppText variant="section" accessibilityRole="header">Horário de trabalho</AppText>
          <Controller control={control} name="standardEntryTime" rules={{ required: 'Informe a entrada.' }} render={({ field: { value, onChange } }) => <Field time label="Entrada padrão (HH:MM)" value={value} onChangeText={onChange} placeholder="08:30" keyboardType="numbers-and-punctuation" error={errors.standardEntryTime?.message} />} />
          <Controller control={control} name="standardExitTime" rules={{ required: 'Informe a saída.' }} render={({ field: { value, onChange } }) => <Field time label="Saída padrão (HH:MM)" value={value} onChangeText={onChange} placeholder="17:20" keyboardType="numbers-and-punctuation" error={errors.standardExitTime?.message} />} />
          <Controller control={control} name="lunchEnabled" render={({ field: { value, onChange } }) => (
            <View style={styles.switchRow}>
              <AppText variant="strong">Usar horário de almoço</AppText>
              <Switch accessibilityLabel="Usar horário de almoço" value={Boolean(value)} onValueChange={onChange} disabled={saving} trackColor={{ true: theme.primary, false: theme.line }} thumbColor={theme.surface} />
            </View>
          )} />
          {lunchEnabled && <Controller control={control} name="lunchDurationMinutes" rules={{ required: 'Informe a duração.' }} render={({ field: { value, onChange } }) => <Field time label="Duração do almoço (minutos)" value={value} onChangeText={onChange} keyboardType="numeric" error={errors.lunchDurationMinutes?.message} />} />}
          <Controller control={control} name="workStartDate" render={({ field: { value, onChange } }) => <Field label="Data de início (AAAA-MM-DD)" value={value} onChangeText={onChange} placeholder="2026-01-05" />} />
          <WorkDaysField selected={days} onChange={setDays} disabled={saving} />
          <Button title={saving ? 'Salvando...' : 'Salvar jornada'} disabled={saving} onPress={handleSubmit(save)} />
        </View>
      </Card>
      <Notice message={error} />
      <Notice message={message} type="success" />
    </Screen>
  )
}

const styles = StyleSheet.create({
  form: { gap: spacing.md },
  switchRow: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: spacing.sm },
})
