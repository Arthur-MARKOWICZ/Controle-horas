import { useCallback, useState } from 'react'
import { useFocusEffect } from '@react-navigation/native'
import { StyleSheet, View } from 'react-native'
import { useForm, Controller } from 'react-hook-form'
import { downloadAndShare } from '../services/fileService'
import { getHistory } from '../services/historyService'
import { errorMessage } from '../utils/errorMessage'
import { currentMonthRange, formatDate, formatSignedDuration, formatTime, formatWorkload } from '../utils/format'
import { AppText, Button, Card, Field, Loading, Notice, Pagination, Row, TimeText, Title } from '../components/Ui'
import { Screen } from '../components/Screen'

function isValidPeriod(startDate, endDate) { const start = new Date(`${startDate}T00:00:00`); const end = new Date(`${endDate}T00:00:00`); return !Number.isNaN(start.getTime()) && !Number.isNaN(end.getTime()) && start <= end }
export default function HistoryScreen() {
  const range = currentMonthRange(); const [history, setHistory] = useState(null); const [loading, setLoading] = useState(false); const [error, setError] = useState(''); const [exporting, setExporting] = useState(false); const [activeRange, setActiveRange] = useState(range); const [offset, setOffset] = useState(0)
  const { control, handleSubmit, getValues, formState: { errors } } = useForm({ defaultValues: range })
  const load = useCallback(async (values, nextOffset = 0) => { try { setLoading(true); setError(''); const response = await getHistory(values.startDate, values.endDate, 10, nextOffset); setHistory(response.data) } catch (err) { setError(errorMessage(err)) } finally { setLoading(false) } }, [])
  useFocusEffect(useCallback(() => { load(activeRange, offset) }, [activeRange, load, offset]))
  const exportFile = async (format) => { try { setExporting(true); setError(''); const values = getValues(); await downloadAndShare(`/api/history/export.${format}?startDate=${values.startDate}&endDate=${values.endDate}`, `historico-horas.${format}`) } catch (err) { setError(errorMessage(err, 'Não foi possível exportar o arquivo.')) } finally { setExporting(false) } }
  const applyFilter = (values) => { setOffset(0); setActiveRange(values) }
  const changePage = (nextOffset) => { setOffset(nextOffset) }
  return <Screen><Title subtitle="Consulte os dias trabalhados por período.">Histórico</Title><Card><Controller control={control} name="startDate" rules={{ required: 'Informe a data inicial.', validate: (_, values) => isValidPeriod(values.startDate, values.endDate) || 'O período deve ser válido, com a data inicial menor ou igual à data final.' }} render={({ field: { value, onChange } }) => <Field label="Data inicial (AAAA-MM-DD)" value={value} onChangeText={onChange} error={errors.startDate?.message} />} /><Controller control={control} name="endDate" rules={{ required: 'Informe a data final.' }} render={({ field: { value, onChange } }) => <Field label="Data final (AAAA-MM-DD)" value={value} onChangeText={onChange} error={errors.endDate?.message} />} /><Button title={loading ? 'Carregando...' : 'Filtrar'} disabled={loading || exporting} onPress={handleSubmit(applyFilter)} /><View style={styles.actions}><Button title="Exportar PDF" variant="secondary" disabled={!history || exporting} onPress={() => exportFile('pdf')} /><Button title="Exportar Excel" variant="secondary" disabled={!history || exporting} onPress={() => exportFile('xlsx')} /></View></Card><Notice message={error} />{loading && !history ? <Loading /> : history && <><Card><AppText variant="section">Resumo do período</AppText><Row><AppText>Horas trabalhadas</AppText><TimeText>{formatWorkload(history.totalWorkedMinutes)}</TimeText></Row><Row><AppText>Saldo do período</AppText><TimeText late={history.totalBalanceMinutes < 0}>{formatSignedDuration(history.totalBalanceMinutes)}</TimeText></Row><Row><AppText>Banco acumulado</AppText><TimeText late={history.hourBankMinutes < 0}>{formatSignedDuration(history.hourBankMinutes)}</TimeText></Row><Row style={styles.lastRow}><View><AppText>Dias trabalhados</AppText><AppText variant="small" tone="muted">{history.workedDayTotals?.inSchedule ?? 0} na jornada · {history.workedDayTotals?.outsideSchedule ?? 0} fora</AppText></View><AppText variant="strong">{history.workedDayTotals?.total ?? 0}</AppText></Row></Card><Card><AppText variant="section">Dias do período</AppText>{history.days.length === 0 ? <AppText tone="muted">Nenhum registro encontrado.</AppText> : history.days.map((day) => <HistoryDayRow key={day.date} day={day} />)}<Pagination pagination={history.pagination} disabled={loading || exporting} onPageChange={changePage} /></Card></>}</Screen>
}

function holidayLabel(holiday) {
  if (holiday.kind === 'BRIDGE') return 'Emenda'
  if (holiday.kind === 'OBSERVED') return 'Folga transferida'
  return holiday.dayOff ? 'Feriado' : 'Feriado trabalhado normalmente'
}

/** Um dia do cartão de ponto: pares Entrada/Saída, motivo do dia sem carga ou falta, total e saldo vindos da API. */
function HistoryDayRow({ day }) {
  const logs = day.workLogs || []
  const dayOff = logs.length === 0 && day.holiday && (day.holiday.dayOff || day.balanceMinutes >= 0)
  return <Row style={styles.day}>
    <View style={styles.dayInfo}>
      <AppText variant="strong">{formatDate(day.date)}</AppText>
      {day.holiday && !dayOff ? <AppText variant="small" tone="muted">{holidayLabel(day.holiday)}</AppText> : null}
      {!day.isComplete ? <AppText variant="small" tone="link">Em andamento</AppText> : null}
      {day.workedOnHoliday ? <AppText variant="small">Trabalhou no feriado</AppText> : null}
      {logs.length > 0 ? <View style={styles.pairs}>{logs.map((log) => <View key={log.id} style={styles.pair}>
        <TimeText size={15}>{formatTime(log.entryAt)}</TimeText>
        <AppText tone="muted">–</AppText>
        {log.exitAt ? <TimeText size={15}>{formatTime(log.exitAt)}</TimeText> : <TimeText size={15} waiting>--:--</TimeText>}
      </View>)}</View>
        : dayOff ? <AppText tone="muted">{holidayLabel(day.holiday)}</AppText>
          : day.balanceMinutes < 0 ? <AppText variant="strong" tone="late">Falta</AppText>
            : <AppText tone="muted">Sem registro</AppText>}
    </View>
    <View style={styles.totals}>
      <TimeText>{formatWorkload(day.workedMinutes)}</TimeText>
      <TimeText size={13} late={day.balanceMinutes < 0} style={day.balanceMinutes < 0 ? null : styles.balance}>{formatSignedDuration(day.balanceMinutes)}</TimeText>
    </View>
  </Row>
}
const styles = StyleSheet.create({ actions: { flexDirection: 'row', gap: 8 }, lastRow: { borderBottomWidth: 0 }, day: { alignItems: 'flex-start' }, dayInfo: { flex: 1, gap: 4 }, pairs: { gap: 2 }, pair: { flexDirection: 'row', alignItems: 'center', gap: 6 }, totals: { alignItems: 'flex-end', gap: 4 }, balance: { opacity: 0.75 } })
