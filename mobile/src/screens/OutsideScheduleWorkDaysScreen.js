import { useCallback, useEffect, useState } from 'react'
import { Alert, Pressable, ScrollView, StyleSheet, View } from 'react-native'
import { AppText, Button, Card, Field, Loading, Notice, Pagination, Row, TimeText, Title } from '../components/Ui'
import { Screen } from '../components/Screen'
import { deleteUserWorkLog, getUserOutsideScheduleWorkDays, updateUserWorkLog } from '../services/historyService'
import { listUsers } from '../services/userService'
import { errorMessage } from '../utils/errorMessage'
import { formatDate, formatTime, formatWorkload } from '../utils/format'
import { useAuth } from '../contexts/AuthContext'
import { useTheme } from '../contexts/ThemeContext'
import { fonts, radius, spacing } from '../styles/theme'

const PAGE_SIZE = 10

function inputValue(instant) {
  const parts = new Intl.DateTimeFormat('sv-SE', { timeZone: 'America/Sao_Paulo', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(new Date(instant))
  const values = Object.fromEntries(parts.filter((part) => part.type !== 'literal').map((part) => [part.type, part.value]))
  return `${values.year}-${values.month}-${values.day} ${values.hour}:${values.minute}`
}

function instant(value) { return new Date(`${value.replace(' ', 'T')}:00-03:00`).toISOString() }

export default function OutsideScheduleWorkDaysScreen() {
  const { theme } = useTheme()
  const { isAdmin } = useAuth()
  const [users, setUsers] = useState([])
  const [userId, setUserId] = useState('')
  const [result, setResult] = useState(null)
  const [offset, setOffset] = useState(0)
  const [editing, setEditing] = useState(null)
  const [form, setForm] = useState({ entryAt: '', exitAt: '' })
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')

  const load = useCallback(async (id, nextOffset = 0) => {
    if (!id) return
    try {
      setLoading(true); setError('')
      const response = await getUserOutsideScheduleWorkDays(id, PAGE_SIZE, nextOffset)
      if (!response.success || !response.data) throw new Error(response.message)
      setResult(response.data)
    } catch (err) {
      setResult(null); setError(errorMessage(err))
    } finally { setLoading(false) }
  }, [])

  useEffect(() => {
    listUsers().then((response) => {
      const items = response.data || []
      setUsers(items); setUserId(items[0]?.id || '')
    }).catch((err) => setError(errorMessage(err)))
  }, [])
  useEffect(() => { void load(userId, offset) }, [load, offset, userId])

  const selectUser = (id) => { setOffset(0); setUserId(id); setEditing(null) }
  const edit = (log) => {
    if (!log.exitAt) return
    setEditing(log); setForm({ entryAt: inputValue(log.entryAt), exitAt: inputValue(log.exitAt) }); setMessage('')
  }
  const save = async () => {
    if (!editing || !userId || !form.entryAt || !form.exitAt) return
    try {
      setSaving(true); setError(''); setMessage('')
      const response = await updateUserWorkLog(userId, editing.id, { entryAt: instant(form.entryAt), exitAt: instant(form.exitAt) })
      if (!response.success) throw new Error(response.message)
      setEditing(null); setForm({ entryAt: '', exitAt: '' }); setOffset(0); await load(userId, 0); setMessage('Registro atualizado.')
    } catch (err) { setError(errorMessage(err)) } finally { setSaving(false) }
  }
  const remove = (log) => {
    Alert.alert('Excluir registro', 'Deseja excluir este registro de ponto? Esta ação não pode ser desfeita.', [
      { text: 'Cancelar', style: 'cancel' },
      { text: 'Excluir', style: 'destructive', onPress: async () => {
        try {
          setSaving(true); setError(''); setMessage('')
          const response = await deleteUserWorkLog(userId, log.id)
          if (!response.success) throw new Error(response.message)
          if (editing?.id === log.id) { setEditing(null); setForm({ entryAt: '', exitAt: '' }) }
          setOffset(0); await load(userId, 0); setMessage('Registro excluído.')
        } catch (err) { setError(errorMessage(err)) } finally { setSaving(false) }
      } },
    ])
  }

  if (loading && users.length === 0) return <Loading />
  return <Screen><ScrollView contentContainerStyle={styles.content}>
    <Title subtitle="Dias com trabalho registrado fora da jornada vigente naquela data.">Dias fora da escala</Title>
    <Card>
      <AppText variant="section">Usuário</AppText>
      {users.map((user) => {
        const selected = userId === user.id
        return <Pressable key={user.id} accessibilityRole="radio" accessibilityState={{ checked: selected }} onPress={() => selectUser(user.id)}
          style={[styles.option, { borderColor: selected ? theme.primary : theme.line, backgroundColor: selected ? theme.primary : theme.surface }]}>
          <AppText style={{ color: selected ? theme.onPrimary : theme.ink }}>{user.name} — {user.email}</AppText>
        </Pressable>
      })}
    </Card>
    {isAdmin && editing && <Card>
      <AppText variant="section">Editar registro</AppText>
      <Field time label="Entrada (AAAA-MM-DD HH:MM)" value={form.entryAt} onChangeText={(entryAt) => setForm({ ...form, entryAt })} placeholder="2026-08-16 08:00" />
      <Field time label="Saída (AAAA-MM-DD HH:MM)" value={form.exitAt} onChangeText={(exitAt) => setForm({ ...form, exitAt })} placeholder="2026-08-16 17:00" />
      <Button title={saving ? 'Salvando...' : 'Salvar alteração'} disabled={saving} onPress={() => void save()} />
      <Button title="Cancelar edição" variant="secondary" disabled={saving} onPress={() => { setEditing(null); setForm({ entryAt: '', exitAt: '' }) }} />
    </Card>}
    <Notice message={error || message} type={error ? 'error' : 'success'} />
    <Card>
      <View>
        <AppText variant="section">Dias encontrados</AppText>
        <AppText variant="small" tone="muted">Cada data é classificada pela jornada vigente naquele dia.</AppText>
      </View>
      {loading && <AppText tone="muted">Carregando...</AppText>}
      {!loading && result?.days?.length === 0 && <AppText tone="muted">Nenhum dia fora da escala foi encontrado.</AppText>}
      {result?.days?.map((day) => <View key={day.date} style={styles.day}>
        <Row>
          <AppText variant="strong">{formatDate(day.date)}</AppText>
          <TimeText size={14} style={styles.duration}>{formatWorkload(day.workedMinutes)}</TimeText>
        </Row>
        {day.workLogs.map((log) => <View key={log.id} style={styles.log}>
          <TimeText>{formatTime(log.entryAt)} – {formatTime(log.exitAt)}</TimeText>
          {isAdmin && <View style={styles.actions}>
            <Button title="Editar" variant="secondary" disabled={saving} onPress={() => edit(log)} />
            <Button title="Excluir" variant="danger" disabled={saving} onPress={() => remove(log)} />
          </View>}
        </View>)}
      </View>)}
      <Pagination pagination={result?.pagination} disabled={loading || saving} onPageChange={setOffset} />
    </Card>
  </ScrollView></Screen>
}

const styles = StyleSheet.create({
  content: { gap: spacing.md },
  option: { borderWidth: 1, borderRadius: radius.control, padding: 10 },
  day: { gap: spacing.sm, paddingBottom: spacing.sm },
  duration: { fontFamily: fonts.timeMedium },
  log: { gap: spacing.sm },
  actions: { flexDirection: 'row', gap: spacing.sm },
})
