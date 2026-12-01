import { useCallback, useEffect, useMemo, useState } from 'react'
import { Alert, StyleSheet, View } from 'react-native'
import { useFocusEffect } from '@react-navigation/native'
import { Controller, useForm } from 'react-hook-form'
import WorkDaysField from '../components/WorkDaysField'
import { AppText, Button, Card, Field, Loading, Notice, Row, Title } from '../components/Ui'
import { Screen } from '../components/Screen'
import { useAuth } from '../contexts/AuthContext'
import { assignManager, createUser, deactivateUser, listUsers, reactivateUser, updateUser } from '../services/userService'
import { errorMessage } from '../utils/errorMessage'
import { DEFAULT_WORK_DAYS } from '../utils/workDays'

const roleLabel = { ADMIN: 'Admin', MANAGER: 'Gestor', USER: 'Colaborador' }

function FormField({ control, errors, name, label, rules, ...props }) {
  return <Controller control={control} name={name} rules={rules} render={({ field: { value, onChange } }) => <Field label={label} value={value} onChangeText={onChange} error={errors[name]?.message} {...props} />} />
}

function Choice({ label, options, value, onChange }) {
  return <View style={styles.choice}>
    <AppText variant="strong" style={styles.choiceLabel}>{label}</AppText>
    <View style={styles.choiceOptions}>
      {options.map((option) => <Button key={option.value} title={option.label} variant={value === option.value ? 'primary' : 'secondary'} accessibilityLabel={`${label}: ${option.label}`} onPress={() => onChange(option.value)} />)}
    </View>
  </View>
}

function UserForm({ initialUser, managers, isAdmin, currentUser, onSave, saving, onCancel }) {
  const [days, setDays] = useState(initialUser?.workDays || DEFAULT_WORK_DAYS)
  const { control, handleSubmit, reset, watch, formState: { errors } } = useForm()
  useEffect(() => {
    reset({ name: initialUser?.name || '', email: initialUser?.email || '', password: '', role: initialUser?.role || 'USER', managerId: initialUser?.managerId || currentUser?.userId || '', standardEntryTime: initialUser?.standardEntryTime?.slice(0, 5) || '08:30', standardExitTime: initialUser?.standardExitTime?.slice(0, 5) || '17:20', lunchEnabled: initialUser?.lunchEnabled ?? true, lunchDurationMinutes: String(initialUser?.lunchDurationMinutes ?? 60), workStartDate: initialUser?.workStartDate || '' })
    setDays(initialUser?.workDays || DEFAULT_WORK_DAYS)
  }, [initialUser, currentUser, reset])
  const selectedRole = watch('role')
  const lunchEnabled = watch('lunchEnabled')
  const fieldProps = { control, errors }
  const submit = (values) => onSave({ ...values, workDays: days, lunchEnabled: Boolean(values.lunchEnabled), lunchDurationMinutes: Number(values.lunchDurationMinutes), workStartDate: values.workStartDate || null })
  const managerOptions = managers.filter((item) => item.id !== initialUser?.id).map((manager) => ({ value: manager.id, label: manager.name }))

  return <Card>
    <AppText variant="section" accessibilityRole="header">{initialUser ? `Editar ${initialUser.name}` : 'Criar usuário'}</AppText>
    <FormField {...fieldProps} name="name" label="Nome" rules={{ required: 'Informe o nome.' }} />
    {!initialUser && <FormField {...fieldProps} name="email" label="E-mail" rules={{ required: 'Informe o e-mail.' }} keyboardType="email-address" autoCapitalize="none" />}
    {!initialUser && <FormField {...fieldProps} name="password" label="Senha" rules={{ required: 'Informe a senha.', minLength: { value: 8, message: 'Mínimo de 8 caracteres.' } }} secureTextEntry />}
    {isAdmin && <Controller control={control} name="role" render={({ field: { value, onChange } }) => <Choice label="Papel" value={value} onChange={onChange} options={['USER', 'MANAGER', 'ADMIN'].map((role) => ({ value: role, label: roleLabel[role] }))} />} />}
    {isAdmin && selectedRole !== 'ADMIN' && <Controller control={control} name="managerId" render={({ field: { value, onChange } }) => <Choice label="Responsável" value={value} onChange={onChange} options={managerOptions} />} />}
    <FormField {...fieldProps} name="standardEntryTime" label="Entrada padrão (HH:MM)" time keyboardType="numbers-and-punctuation" />
    <FormField {...fieldProps} name="standardExitTime" label="Saída padrão (HH:MM)" time keyboardType="numbers-and-punctuation" />
    <Controller control={control} name="lunchEnabled" render={({ field: { value, onChange } }) => <Button variant="secondary" title={value ? 'Almoço: ativado' : 'Almoço: desativado'} onPress={() => onChange(!value)} />} />
    {lunchEnabled && <FormField {...fieldProps} name="lunchDurationMinutes" label="Duração do almoço (minutos)" time keyboardType="numeric" />}
    <FormField {...fieldProps} name="workStartDate" label="Data de início (AAAA-MM-DD)" time keyboardType="numbers-and-punctuation" />
    <WorkDaysField selected={days} onChange={setDays} disabled={saving} />
    <Button title={saving ? 'Salvando...' : initialUser ? 'Salvar' : 'Criar usuário'} disabled={saving} onPress={handleSubmit(submit)} />
    {onCancel && <Button title="Cancelar" variant="secondary" disabled={saving} onPress={onCancel} />}
  </Card>
}

export default function UsersScreen() {
  const { isAdmin, user: currentUser } = useAuth()
  const [users, setUsers] = useState([]); const [editing, setEditing] = useState(null); const [loading, setLoading] = useState(true); const [saving, setSaving] = useState(false); const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const activeUsers = useMemo(() => users.filter((item) => !item.deactivatedAt), [users])
  const deactivatedUsers = useMemo(() => users.filter((item) => item.deactivatedAt), [users])
  const managers = useMemo(() => activeUsers.filter((item) => ['ADMIN', 'MANAGER'].includes(item.role)), [activeUsers])
  // Só ADMIN desativa, nunca a própria conta; o backend ainda confere a árvore de criação.
  const canDeactivate = (item) => isAdmin && item.id !== currentUser?.userId
  const setActive = async (item, active) => {
    try {
      setSaving(true); setError(''); setMessage('')
      if (active) await reactivateUser(item.id); else await deactivateUser(item.id)
      setMessage(active ? 'Usuário reativado.' : 'Usuário desativado. O histórico de ponto foi mantido.')
      await load()
    } catch (err) { setError(errorMessage(err)) } finally { setSaving(false) }
  }
  const confirmDeactivate = (item) => Alert.alert(
    'Desativar usuário',
    `Desativar ${item.name}? A pessoa perde o acesso ao sistema, mas o histórico de ponto é mantido e a conta pode ser reativada.`,
    [{ text: 'Cancelar', style: 'cancel' }, { text: 'Desativar', style: 'destructive', onPress: () => { void setActive(item, false) } }],
  )
  const load = useCallback(async () => { try { setLoading(true); const response = await listUsers(); setUsers(response.data || []) } catch (err) { setError(errorMessage(err)) } finally { setLoading(false) } }, [])
  useFocusEffect(useCallback(() => { load() }, [load]))
  const save = async (values) => { try { if (!values.workDays.length) throw new Error('Selecione ao menos um dia de trabalho.'); setSaving(true); setError(''); if (editing) { await updateUser(editing.id, { ...values, role: isAdmin ? values.role : undefined, managerId: undefined }); if (isAdmin && editing.role !== 'ADMIN' && values.managerId !== editing.managerId) await assignManager(editing.id, values.managerId || null) } else await createUser({ ...values, role: isAdmin ? values.role : 'USER', managerId: isAdmin ? values.managerId || null : null }); setEditing(null); await load() } catch (err) { setError(errorMessage(err)) } finally { setSaving(false) } }
  if (loading && users.length === 0) return <Loading />
  return <Screen>
    <Title subtitle="Crie e organize as contas da sua equipe.">Usuários</Title>
    <Notice message={error} />
    <Notice message={message} type="success" />
    {editing
      ? <UserForm initialUser={editing} managers={managers} isAdmin={isAdmin} currentUser={currentUser} onSave={save} saving={saving} onCancel={() => setEditing(null)} />
      : <UserForm managers={managers} isAdmin={isAdmin} currentUser={currentUser} onSave={save} saving={saving} />}
    <Card>
      <AppText variant="section" accessibilityRole="header">Equipe</AppText>
      {activeUsers.length === 0
        ? <AppText tone="muted">Nenhum usuário encontrado.</AppText>
        : activeUsers.map((item) => <Row key={item.id}>
          <View style={styles.userInfo}>
            <AppText variant="strong">{item.name}</AppText>
            <AppText variant="small" tone="muted">{item.email}</AppText>
            <AppText variant="small">{roleLabel[item.role] || item.role}</AppText>
            <AppText variant="small" tone="muted">Responsável: {users.find((person) => person.id === item.managerId)?.name || 'Nenhum'}</AppText>
          </View>
          <View style={styles.rowActions}>
            <Button variant="secondary" title="Editar" accessibilityLabel={`Editar ${item.name}`} disabled={saving} onPress={() => setEditing(item)} />
            {canDeactivate(item) && <Button variant="danger" title="Desativar" accessibilityLabel={`Desativar ${item.name}`} disabled={saving} onPress={() => confirmDeactivate(item)} />}
          </View>
        </Row>)}
    </Card>
    {deactivatedUsers.length > 0 && <Card>
      <AppText variant="section" accessibilityRole="header">Desativados</AppText>
      <AppText variant="small" tone="muted">Sem acesso ao sistema; o histórico de ponto continua guardado.</AppText>
      {deactivatedUsers.map((item) => <Row key={item.id}>
        <View style={styles.userInfo}>
          <AppText variant="strong">{item.name}</AppText>
          <AppText variant="small" tone="muted">{item.email}</AppText>
          <AppText variant="small">{roleLabel[item.role] || item.role}</AppText>
        </View>
        {isAdmin && <Button variant="secondary" title="Reativar" accessibilityLabel={`Reativar ${item.name}`} disabled={saving} onPress={() => { void setActive(item, true) }} />}
      </Row>)}
    </Card>}
  </Screen>
}

const styles = StyleSheet.create({
  choice: { gap: 6 },
  choiceLabel: { fontSize: 13 },
  choiceOptions: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  userInfo: { flex: 1, gap: 2 },
  rowActions: { gap: 8 },
})
