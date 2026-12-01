import { useCallback, useState } from 'react'
import { useFocusEffect } from '@react-navigation/native'
import { StyleSheet, View } from 'react-native'
import { getTodayDashboard, registerWorkLog } from '../services/dashboardService'
import { errorMessage } from '../utils/errorMessage'
import { formatSignedDuration, formatTime, formatWorkload } from '../utils/format'
import { AppText, Button, Card, FlapNumber, Loading, Notice, Row, TimeText, Title } from '../components/Ui'
import { Screen } from '../components/Screen'
import { useTheme } from '../contexts/ThemeContext'
import { fonts, radius, spacing } from '../styles/theme'

const EMPTY_TIME = '--:--'

function formatDayTitle(date) {
  const day = new Date(`${date}T12:00:00Z`)
  const weekday = new Intl.DateTimeFormat('pt-BR', { weekday: 'long', timeZone: 'UTC' }).format(day).replace('-feira', '')
  const dayAndMonth = new Intl.DateTimeFormat('pt-BR', { day: 'numeric', month: 'long', timeZone: 'UTC' }).format(day)
  return `${weekday.charAt(0).toUpperCase()}${weekday.slice(1)}, ${dayAndMonth}`
}

function journeyState(data) {
  if (!data.scheduleConfigured) return ''
  if (data.nextAction === 'PAUSE_OR_EXIT') return 'Em jornada'
  if (data.nextAction === 'RESUME') return data.workLogs[data.workLogs.length - 1]?.closeReason === 'LUNCH' ? 'Em almoço' : 'Em pausa'
  return ''
}

function holidayNotice(holiday) {
  if (holiday.kind === 'BRIDGE') return '— emenda de feriado: hoje não há carga de trabalho prevista.'
  if (holiday.kind === 'OBSERVED') return '— folga transferida deste feriado: hoje não há carga de trabalho prevista.'
  return holiday.dayOff ? '— feriado: hoje não há carga de trabalho prevista.' : '— feriado, mas a carga de trabalho de hoje continua valendo.'
}

const statusLabel = (log) => !log.exitAt ? 'Em andamento' : log.closeReason === 'LUNCH' ? 'Almoço' : log.closeReason === 'PAUSE' ? 'Pausa' : 'Saída'
const signedTone = (minutes) => minutes < 0 ? 'negative' : minutes > 0 ? 'positive' : 'neutral'

function FlapCell({ label, value, tone, wide, divided, children }) {
  const { theme } = useTheme()
  return (
    <View style={[styles.cell, wide ? styles.wide : styles.half, divided && styles.divided, { borderColor: theme.boardEdge }]}>
      <AppText variant="label" style={{ color: theme.boardLabel }}>{label}</AppText>
      {value ? <FlapNumber value={value} tone={tone} /> : <TimeText size={22} style={{ color: theme.boardLabel }}>{EMPTY_TIME}</TimeText>}
      {children}
    </View>
  )
}

export default function DashboardScreen({ navigation }) {
  const { theme } = useTheme()
  const [data, setData] = useState(null); const [error, setError] = useState(''); const [loading, setLoading] = useState(true); const [submitting, setSubmitting] = useState(false)
  const load = useCallback(async () => { try { setLoading(true); setError(''); const response = await getTodayDashboard(); setData(response.data) } catch (err) { setError(errorMessage(err)) } finally { setLoading(false) } }, [])
  useFocusEffect(useCallback(() => { load() }, [load]))
  const action = async (name) => { try { setSubmitting(true); setError(''); await registerWorkLog(name); await load() } catch (err) { setError(errorMessage(err)) } finally { setSubmitting(false) } }
  if (loading && !data) return <Loading />
  if (!data) return <Screen><Notice message={error} /><Button title="Tentar novamente" onPress={load} /></Screen>

  const configured = data.scheduleConfigured
  const state = journeyState(data)
  const boardValue = (value) => configured ? value : null
  const subtitle = configured
    ? <>{state || 'Sem jornada aberta'} · carga de <TimeText size={15} style={{ fontFamily: fonts.timeMedium }}>{formatWorkload(data.dailyWorkloadMinutes)}</TimeText></>
    : 'Jornada não configurada'

  return (
    <Screen>
      <Title subtitle={subtitle}>{formatDayTitle(data.date)}</Title>

      {!configured && (
        <View style={[styles.notice, { backgroundColor: theme.lateBackground }]}>
          <AppText>Sua jornada de trabalho ainda não foi configurada. Defina horários, dias de trabalho e almoço para começar a usar o sistema.</AppText>
          <Button variant="secondary" title="Configurar jornada" onPress={() => navigation.navigate('Jornada')} />
        </View>
      )}

      {data.holiday && (
        <View style={[styles.notice, { backgroundColor: theme.noticeBackground }]}>
          <AppText><AppText variant="strong">{data.holiday.name}</AppText> {holidayNotice(data.holiday)}</AppText>
        </View>
      )}

      <View accessibilityLabel="Resumo do dia" style={[styles.board, { backgroundColor: theme.board }]}>
        <FlapCell wide label="Saída prevista" value={boardValue(data.expectedExitAt ? formatTime(data.expectedExitAt) : null)}>
          {state ? <AppText variant="label" style={{ color: theme.boardPositive }}>{state === 'Em jornada' ? '● ' : ''}{state}</AppText> : null}
        </FlapCell>
        <FlapCell label="Horas hoje" value={boardValue(formatWorkload(data.workedMinutesToday ?? 0))} />
        <FlapCell divided label="Tempo em pausa" value={boardValue(formatWorkload(data.pausedMinutesToday ?? 0))} />
        <FlapCell label="Saldo do dia" value={boardValue(formatSignedDuration(data.balanceMinutesToday ?? 0))} tone={(data.balanceMinutesToday ?? 0) < 0 ? 'negative' : 'neutral'} />
        <FlapCell divided label="Banco de horas" value={boardValue(formatSignedDuration(data.hourBankMinutes ?? 0))} tone={signedTone(data.hourBankMinutes ?? 0)} />
      </View>

      {configured && (
        <View style={styles.actions}>
          {data.nextAction === 'ENTRY' && <Button title={submitting ? 'Registrando...' : 'Registrar entrada'} disabled={submitting} onPress={() => action('entry')} />}
          {data.nextAction === 'PAUSE_OR_EXIT' && <>
            <Button title={submitting ? 'Registrando...' : 'Registrar saída'} disabled={submitting} onPress={() => action('exit')} />
            <View style={styles.secondaryActions}>
              <View style={styles.flex}><Button variant="secondary" title="Pausar" disabled={submitting} onPress={() => action('pause')} /></View>
              {data.lunchEnabled && <View style={styles.flex}><Button variant="secondary" title="Almoço" disabled={submitting} onPress={() => action('lunch')} /></View>}
            </View>
          </>}
          {data.nextAction === 'RESUME' && <Button title={submitting ? 'Registrando...' : 'Retomar'} disabled={submitting} onPress={() => action('resume')} />}
        </View>
      )}

      <Notice message={error} />

      <Card>
        <AppText variant="section">Registros de hoje</AppText>
        {data.workLogs.length === 0
          ? <AppText tone="muted">Nenhum horário registrado hoje.</AppText>
          : data.workLogs.map((log) => (
            <Row key={log.id}>
              <View style={styles.times}>
                <TimeText>{formatTime(log.entryAt)}</TimeText>
                <TimeText waiting={!log.exitAt}>{log.exitAt ? formatTime(log.exitAt) : EMPTY_TIME}</TimeText>
              </View>
              <AppText variant="strong" tone={log.exitAt ? 'ink' : 'primary'}>{statusLabel(log)}</AppText>
            </Row>
          ))}
      </Card>
    </Screen>
  )
}

const styles = StyleSheet.create({
  notice: { borderRadius: radius.panel, padding: spacing.md, gap: spacing.sm },
  board: { borderRadius: radius.panel, flexDirection: 'row', flexWrap: 'wrap', overflow: 'hidden' },
  cell: { padding: spacing.md, gap: spacing.sm },
  wide: { width: '100%' },
  half: { width: '50%', borderTopWidth: 1 },
  divided: { borderLeftWidth: 1 },
  actions: { gap: spacing.sm },
  secondaryActions: { flexDirection: 'row', gap: spacing.sm },
  flex: { flex: 1 },
  times: { flexDirection: 'row', gap: spacing.md },
})
