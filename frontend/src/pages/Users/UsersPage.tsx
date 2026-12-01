import { useEffect, useMemo, useRef, useState } from 'react'
import { useForm } from 'react-hook-form'
import MainLayout from '../../layouts/MainLayout'
import WorkDaysField from '../../components/WorkDaysField/WorkDaysField'
import { useAuth } from '../../hooks/useAuth'
import { useUsers } from '../../hooks/useUsers'
import { formatInstantDate, formatTimeInput, formatWorkload } from '../../utils/formatTime'
import { DEFAULT_WORK_DAYS, normalizeWorkDays } from '../../utils/workDays'
import ui from '../../styles/ui.module.css'
import styles from './UsersPage.module.css'
import type { ManagedUser, UserRole } from '../../types/api'

interface UserFormValues {
  name: string
  email: string
  password: string
  role: UserRole
  managerId: string
  standardEntryTime: string
  standardExitTime: string
  lunchEnabled: boolean
  lunchDurationMinutes: number
  workStartDate: string
}

type EditUserFormValues = Omit<UserFormValues, 'password'>

const ROLE_LABELS: Record<UserRole, string> = {
  ADMIN: 'Admin',
  MANAGER: 'Gestor',
  USER: 'Colaborador',
}

const inputClass = (hasError: boolean) => (hasError ? `${ui.input} ${ui.inputError}` : ui.input)

interface UserTableProps {
  users: ManagedUser[]
  managers: ManagedUser[]
  isAdmin: boolean
  isSubmitting: boolean
  onEdit: (userId: string) => void
  onAssignManager: (userId: string, managerId: string) => void
  canDeactivate: (user: ManagedUser) => boolean
  onDeactivate: (user: ManagedUser) => void
}

function UserTable({ users, managers, isAdmin, isSubmitting, onEdit, onAssignManager, canDeactivate, onDeactivate }: UserTableProps) {
  return (
    <div className={ui.tableWrap}>
      <table className={`${ui.table} ${styles.table}`}>
        <thead>
          <tr>
            <th scope="col">Nome</th>
            <th scope="col">E-mail</th>
            <th scope="col">Papel</th>
            {isAdmin && <th scope="col">Responsável</th>}
            <th scope="col">Carga</th>
            <th scope="col"><span className={ui.visuallyHidden}>Ações</span></th>
          </tr>
        </thead>
        <tbody>
          {users.map((user) => (
            <tr key={user.id}>
              <th scope="row" className={styles.nameCell}>{user.name}</th>
              <td className={ui.muted}>{user.email}</td>
              <td>{ROLE_LABELS[user.role] || user.role}</td>
              {isAdmin && (
                <td>
                  {user.role !== 'ADMIN' ? (
                    <select
                      className={`${ui.input} ${styles.inlineSelect}`}
                      aria-label={`Responsável de ${user.name}`}
                      disabled={isSubmitting}
                      value={user.managerId || ''}
                      onChange={(event) => onAssignManager(user.id, event.target.value)}
                    >
                      <option value="">Nenhum</option>
                      {managers
                        .filter((manager) => manager.id !== user.id)
                        .map((manager) => (
                          <option key={manager.id} value={manager.id}>{manager.name}</option>
                        ))}
                    </select>
                  ) : <span className={ui.muted}>—</span>}
                </td>
              )}
              <td className={ui.duration}>{formatWorkload(user.dailyWorkloadMinutes)}</td>
              <td className={styles.actionsCell}>
                <button
                  type="button"
                  className={`${ui.button} ${ui.buttonSmall}`}
                  disabled={isSubmitting}
                  aria-label={`Editar ${user.name}`}
                  onClick={() => onEdit(user.id)}
                >
                  Editar
                </button>
                {canDeactivate(user) && (
                  <button
                    type="button"
                    className={`${ui.buttonDanger} ${ui.buttonSmall}`}
                    disabled={isSubmitting}
                    aria-label={`Desativar ${user.name}`}
                    onClick={() => onDeactivate(user)}
                  >
                    Desativar
                  </button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function UsersPage() {
  const { user: currentUser, isAdmin } = useAuth()
  const {
    users,
    isLoading,
    isSubmitting,
    error,
    message,
    createUser,
    updateUser,
    assignManager,
    setUserActive,
  } = useUsers()

  const [editingUserId, setEditingUserId] = useState<string | null>(null)
  const editSectionRef = useRef<HTMLElement>(null)
  const [createWorkDays, setCreateWorkDays] = useState(DEFAULT_WORK_DAYS)
  const [editWorkDays, setEditWorkDays] = useState(DEFAULT_WORK_DAYS)
  const [createWorkDaysError, setCreateWorkDaysError] = useState('')
  const [editWorkDaysError, setEditWorkDaysError] = useState('')
  const {
    register,
    handleSubmit,
    reset,
    watch,
    formState: { errors },
  } = useForm<UserFormValues>({
    defaultValues: {
      name: '',
      email: '',
      password: '',
      role: 'USER',
      managerId: currentUser?.userId || '',
      standardEntryTime: '08:30',
      standardExitTime: '17:20',
      lunchEnabled: true,
      lunchDurationMinutes: 60,
      workStartDate: '',
    },
  })

  const selectedRole = watch('role')
  const createLunchEnabled = watch('lunchEnabled')

  const {
    register: registerEdit,
    handleSubmit: handleSubmitEdit,
    reset: resetEdit,
    watch: watchEdit,
    formState: { errors: errorsEdit },
  } = useForm<EditUserFormValues>()

  const editLunchEnabled = watchEdit('lunchEnabled')

  useEffect(() => {
    if (!editingUserId) {
      return
    }
    const user = users.find((item) => item.id === editingUserId)
    if (!user) {
      return
    }
    resetEdit({
      name: user.name,
      email: user.email,
      role: user.role,
      managerId: user.managerId || '',
      workStartDate: user.workStartDate || '',
      standardEntryTime: formatTimeInput(user.standardEntryTime),
      standardExitTime: formatTimeInput(user.standardExitTime),
      lunchEnabled: user.lunchEnabled ?? true,
      lunchDurationMinutes: user.lunchDurationMinutes ?? 60,
    })
    setEditWorkDays(normalizeWorkDays(user.workDays))
  }, [editingUserId, users, resetEdit])

  useEffect(() => {
    if (editingUserId) {
      editSectionRef.current?.scrollIntoView?.({ block: 'start' })
    }
  }, [editingUserId])

  const activeUsers = useMemo(() => users.filter((user) => !user.deactivatedAt), [users])
  const deactivatedUsers = useMemo(() => users.filter((user) => Boolean(user.deactivatedAt)), [users])

  const managers = useMemo(
    () => activeUsers.filter((user) => user.role === 'MANAGER' || user.role === 'ADMIN'),
    [activeUsers],
  )

  const hierarchyGroups = useMemo(() => {
    const leaders = activeUsers.filter((user) => user.role === 'ADMIN' || user.role === 'MANAGER')
    return leaders.map((root) => ({
      root,
      team: activeUsers.filter((user) => user.managerId === root.id),
    }))
  }, [activeUsers])

  // Só ADMIN desativa, nunca a própria conta; o backend ainda confere a árvore de criação.
  const canDeactivate = (user: ManagedUser) => isAdmin && user.id !== currentUser?.userId

  const onDeactivate = (user: ManagedUser) => {
    const confirmed = window.confirm(
      `Desativar ${user.name}? A pessoa perde o acesso ao sistema, mas o histórico de ponto é mantido e a conta pode ser reativada.`,
    )
    if (confirmed) void setUserActive(user.id, false)
  }

  const usersWithoutManager = useMemo(
    () => activeUsers.filter(
      (user) => !user.managerId
        && user.role === 'USER',
    ),
    [activeUsers],
  )

  const onCreate = async (values: UserFormValues) => {
    if (!Array.isArray(createWorkDays) || createWorkDays.length === 0) {
      setCreateWorkDaysError('Selecione pelo menos um dia de trabalho.')
      return
    }
    setCreateWorkDaysError('')
    const selectedWorkDays = normalizeWorkDays(createWorkDays)
    const success = await createUser({
      name: values.name,
      email: values.email,
      password: values.password,
      role: isAdmin ? values.role : 'USER',
      managerId: isAdmin
        ? (values.managerId || currentUser?.userId || null)
        : null,
      workStartDate: values.workStartDate || null,
      standardEntryTime: values.standardEntryTime,
      standardExitTime: values.standardExitTime,
      lunchEnabled: Boolean(values.lunchEnabled),
      lunchDurationMinutes: Number(values.lunchDurationMinutes),
      workDays: selectedWorkDays,
    })
    if (success) {
      reset({
        name: '',
        email: '',
        password: '',
        role: 'USER',
        managerId: currentUser?.userId || '',
        standardEntryTime: '08:30',
        standardExitTime: '17:20',
        lunchEnabled: true,
        lunchDurationMinutes: 60,
        workStartDate: '',
      })
      setCreateWorkDays(DEFAULT_WORK_DAYS)
    }
  }

  const onUpdate = async (values: EditUserFormValues) => {
    if (!editingUserId) return
    if (!Array.isArray(editWorkDays) || editWorkDays.length === 0) {
      setEditWorkDaysError('Selecione pelo menos um dia de trabalho.')
      return
    }
    setEditWorkDaysError('')
    const selectedWorkDays = normalizeWorkDays(editWorkDays)
    const editingUser = users.find((item) => item.id === editingUserId)
    const success = await updateUser(editingUserId, {
      name: values.name,
      email: isAdmin ? values.email : undefined,
      role: isAdmin ? values.role : undefined,
      managerId: isAdmin && values.managerId ? values.managerId : undefined,
      workStartDate: values.workStartDate || null,
      standardEntryTime: values.standardEntryTime,
      standardExitTime: values.standardExitTime,
      lunchEnabled: Boolean(values.lunchEnabled),
      lunchDurationMinutes: Number(values.lunchDurationMinutes),
      workDays: selectedWorkDays,
    })
    if (!success) {
      return
    }
    if (isAdmin && editingUser && editingUser.role !== 'ADMIN') {
      const nextManagerId = values.managerId || null
      const previousManagerId = editingUser.managerId || null
      if (nextManagerId !== previousManagerId) {
        await assignManager(editingUserId, nextManagerId)
      }
    }
    setEditingUserId(null)
  }

  const onAssignManager = async (userId: string, managerId: string) => {
    await assignManager(userId, managerId || null)
  }

  return (
    <MainLayout>
      <main className={ui.page}>
        <header className={ui.pageHeader}>
          <div>
            <h1 className={ui.pageTitle}>Usuários</h1>
            <p className={ui.pageSubtitle}>
              Você gerencia os usuários da sua árvore: os que você criou e os criados por quem está abaixo.
            </p>
          </div>
        </header>

        {error && <p className={ui.alert} role="alert">{error}</p>}
        {!error && message && <p className={`${ui.success} ${styles.message}`} role="status">{message}</p>}

        <div className={ui.stack}>
          <section className={ui.panel} aria-labelledby="create-user-title">
            <div className={ui.panelHeader}>
              <div>
                <h2 id="create-user-title" className={ui.panelTitle}>Criar usuário</h2>
                <p className={ui.panelSubtitle}>Contas criadas na página de cadastro entram como Admin da empresa.</p>
              </div>
            </div>
            <form className={ui.form} onSubmit={handleSubmit(onCreate)} noValidate>
              <div className={ui.fieldRow}>
                <div className={ui.field}>
                  <label className={ui.label} htmlFor="name">Nome</label>
                  <input
                    id="name"
                    className={inputClass(Boolean(errors.name))}
                    disabled={isSubmitting}
                    aria-invalid={Boolean(errors.name)}
                    {...register('name', { required: 'Informe o nome.' })}
                  />
                  {errors.name && <p className={ui.fieldError}>{errors.name.message}</p>}
                </div>
                <div className={ui.field}>
                  <label className={ui.label} htmlFor="email">E-mail</label>
                  <input
                    id="email"
                    type="email"
                    className={inputClass(Boolean(errors.email))}
                    disabled={isSubmitting}
                    aria-invalid={Boolean(errors.email)}
                    {...register('email', { required: 'Informe o e-mail.' })}
                  />
                  {errors.email && <p className={ui.fieldError}>{errors.email.message}</p>}
                </div>
                <div className={ui.field}>
                  <label className={ui.label} htmlFor="password">Senha</label>
                  <input
                    id="password"
                    type="password"
                    className={inputClass(Boolean(errors.password))}
                    disabled={isSubmitting}
                    aria-invalid={Boolean(errors.password)}
                    {...register('password', {
                      required: 'Informe a senha.',
                      minLength: { value: 8, message: 'Mínimo de 8 caracteres.' },
                      maxLength: { value: 72, message: 'Máximo de 72 caracteres.' },
                      pattern: {
                        value: /^(?=.*[A-Za-z])(?=.*\d).+$/,
                        message: 'A senha deve conter pelo menos uma letra e um número.',
                      },
                    })}
                  />
                  {errors.password && <p className={ui.fieldError}>{errors.password.message}</p>}
                </div>
              </div>

              <div className={ui.fieldRow}>
                {isAdmin ? (
                  <div className={ui.field}>
                    <label className={ui.label} htmlFor="role">Papel</label>
                    <select id="role" className={ui.input} disabled={isSubmitting} {...register('role')}>
                      <option value="USER">Colaborador</option>
                      <option value="MANAGER">Gestor</option>
                      <option value="ADMIN">Admin</option>
                    </select>
                  </div>
                ) : (
                  <div className={ui.field}>
                    <label className={ui.label} htmlFor="roleReadonly">Papel</label>
                    <input id="roleReadonly" className={ui.input} value="Colaborador" disabled readOnly />
                  </div>
                )}
                {isAdmin && selectedRole !== 'ADMIN' && (
                  <div className={ui.field}>
                    <label className={ui.label} htmlFor="managerId">Responsável (gestor)</label>
                    <select id="managerId" className={ui.input} disabled={isSubmitting} {...register('managerId')}>
                      <option value={currentUser?.userId || ''}>Eu (Admin)</option>
                      {managers
                        .filter((manager) => manager.id !== currentUser?.userId)
                        .map((manager) => (
                          <option key={manager.id} value={manager.id}>{manager.name}</option>
                        ))}
                    </select>
                  </div>
                )}
                <div className={ui.field}>
                  <label className={ui.label} htmlFor="workStartDate">Data de início</label>
                  <input
                    id="workStartDate"
                    type="date"
                    className={ui.input}
                    disabled={isSubmitting}
                    {...register('workStartDate')}
                  />
                </div>
              </div>

              <div className={ui.fieldRow}>
                <div className={ui.field}>
                  <label className={ui.label} htmlFor="standardEntryTime">Entrada padrão</label>
                  <input
                    id="standardEntryTime"
                    type="time"
                    className={`${ui.input} ${styles.timeInput}`}
                    disabled={isSubmitting}
                    {...register('standardEntryTime')}
                  />
                </div>
                <div className={ui.field}>
                  <label className={ui.label} htmlFor="standardExitTime">Saída padrão</label>
                  <input
                    id="standardExitTime"
                    type="time"
                    className={`${ui.input} ${styles.timeInput}`}
                    disabled={isSubmitting}
                    {...register('standardExitTime')}
                  />
                </div>
                <div className={ui.field}>
                  <label className={ui.label} htmlFor="lunchDurationMinutes">Duração do almoço (minutos)</label>
                  <input
                    id="lunchDurationMinutes"
                    type="number"
                    min="0"
                    max="240"
                    className={`${inputClass(Boolean(errors.lunchDurationMinutes))} ${styles.timeInput}`}
                    disabled={isSubmitting || !createLunchEnabled}
                    aria-invalid={Boolean(errors.lunchDurationMinutes)}
                    {...register('lunchDurationMinutes', {
                      valueAsNumber: true,
                      min: { value: 0, message: 'Mínimo de 0 minutos.' },
                      max: { value: 240, message: 'Máximo de 240 minutos.' },
                    })}
                  />
                  {errors.lunchDurationMinutes && (
                    <p className={ui.fieldError}>{errors.lunchDurationMinutes.message}</p>
                  )}
                </div>
              </div>

              <label htmlFor="lunchEnabled" className={ui.checkbox}>
                <input id="lunchEnabled" type="checkbox" disabled={isSubmitting} {...register('lunchEnabled')} />
                Usar horário de almoço
              </label>

              <WorkDaysField
                idPrefix="createWorkDay"
                selectedDays={createWorkDays}
                onChange={setCreateWorkDays}
                disabled={isSubmitting}
              />
              {createWorkDaysError && <p className={ui.fieldError} role="alert">{createWorkDaysError}</p>}

              <div className={ui.formActions}>
                <button type="submit" className={`${ui.buttonPrimary} ${styles.submitButton}`} disabled={isSubmitting}>
                  {isSubmitting ? 'Salvando...' : 'Criar usuário'}
                </button>
              </div>
            </form>
          </section>

          {editingUserId && (
            <section ref={editSectionRef} className={ui.panel} aria-labelledby="edit-user-title">
              <div className={ui.panelHeader}>
                <h2 id="edit-user-title" className={ui.panelTitle}>Editar usuário</h2>
              </div>
              <form className={ui.form} onSubmit={handleSubmitEdit(onUpdate)} noValidate>
                <div className={ui.fieldRow}>
                  <div className={ui.field}>
                    <label className={ui.label} htmlFor="editName">Nome</label>
                    <input
                      id="editName"
                      className={inputClass(Boolean(errorsEdit.name))}
                      disabled={isSubmitting}
                      aria-invalid={Boolean(errorsEdit.name)}
                      {...registerEdit('name', { required: 'Informe o nome.' })}
                    />
                    {errorsEdit.name && <p className={ui.fieldError}>{errorsEdit.name.message}</p>}
                  </div>
                  {isAdmin && (
                    <div className={ui.field}>
                      <label className={ui.label} htmlFor="editEmail">E-mail</label>
                      <input
                        id="editEmail"
                        type="email"
                        autoComplete="email"
                        className={inputClass(Boolean(errorsEdit.email))}
                        disabled={isSubmitting}
                        aria-invalid={Boolean(errorsEdit.email)}
                        {...registerEdit('email', {
                          required: 'Informe o e-mail.',
                          pattern: { value: /^[^\s@]+@[^\s@]+\.[^\s@]+$/, message: 'Informe um e-mail válido.' },
                        })}
                      />
                      {errorsEdit.email && <p className={ui.fieldError}>{errorsEdit.email.message}</p>}
                    </div>
                  )}
                </div>

                <div className={ui.fieldRow}>
                  {isAdmin && (
                    <div className={ui.field}>
                      <label className={ui.label} htmlFor="editRole">Papel</label>
                      <select id="editRole" className={ui.input} disabled={isSubmitting} {...registerEdit('role')}>
                        <option value="USER">Colaborador</option>
                        <option value="MANAGER">Gestor</option>
                        <option value="ADMIN">Admin</option>
                      </select>
                    </div>
                  )}
                  {isAdmin && (
                    <div className={ui.field}>
                      <label className={ui.label} htmlFor="editManagerId">Responsável</label>
                      <select id="editManagerId" className={ui.input} disabled={isSubmitting} {...registerEdit('managerId')}>
                        <option value="">Nenhum</option>
                        {managers
                          .filter((manager) => manager.id !== editingUserId)
                          .map((manager) => (
                            <option key={manager.id} value={manager.id}>{manager.name}</option>
                          ))}
                      </select>
                    </div>
                  )}
                  <div className={ui.field}>
                    <label className={ui.label} htmlFor="editWorkStartDate">Data de início</label>
                    <input
                      id="editWorkStartDate"
                      type="date"
                      className={ui.input}
                      disabled={isSubmitting}
                      {...registerEdit('workStartDate')}
                    />
                  </div>
                </div>

                <div className={ui.fieldRow}>
                  <div className={ui.field}>
                    <label className={ui.label} htmlFor="editEntry">Entrada padrão</label>
                    <input
                      id="editEntry"
                      type="time"
                      className={`${ui.input} ${styles.timeInput}`}
                      disabled={isSubmitting}
                      {...registerEdit('standardEntryTime')}
                    />
                  </div>
                  <div className={ui.field}>
                    <label className={ui.label} htmlFor="editExit">Saída padrão</label>
                    <input
                      id="editExit"
                      type="time"
                      className={`${ui.input} ${styles.timeInput}`}
                      disabled={isSubmitting}
                      {...registerEdit('standardExitTime')}
                    />
                  </div>
                  <div className={ui.field}>
                    <label className={ui.label} htmlFor="editLunchDuration">Duração do almoço (minutos)</label>
                    <input
                      id="editLunchDuration"
                      type="number"
                      min="0"
                      max="240"
                      className={`${ui.input} ${styles.timeInput}`}
                      disabled={isSubmitting || !editLunchEnabled}
                      {...registerEdit('lunchDurationMinutes', { valueAsNumber: true })}
                    />
                  </div>
                </div>

                <label htmlFor="editLunchEnabled" className={ui.checkbox}>
                  <input id="editLunchEnabled" type="checkbox" disabled={isSubmitting} {...registerEdit('lunchEnabled')} />
                  Usar horário de almoço
                </label>

                <WorkDaysField
                  idPrefix="editWorkDay"
                  selectedDays={editWorkDays}
                  onChange={setEditWorkDays}
                  disabled={isSubmitting}
                />
                {editWorkDaysError && <p className={ui.fieldError} role="alert">{editWorkDaysError}</p>}

                <div className={ui.formActions}>
                  <button type="button" className={ui.button} onClick={() => setEditingUserId(null)}>
                    Cancelar
                  </button>
                  <button type="submit" className={ui.buttonPrimary} disabled={isSubmitting}>Salvar</button>
                </div>
              </form>
            </section>
          )}

          <section className={ui.panel} aria-labelledby="hierarchy-title">
            <div className={ui.panelHeader}>
              <div>
                <h2 id="hierarchy-title" className={ui.panelTitle}>Equipe e hierarquia</h2>
                <p className={ui.panelSubtitle}>Cada responsável aparece com quem está vinculado a ele.</p>
              </div>
            </div>
            {isLoading ? (
              <p className={ui.empty}>Carregando usuários...</p>
            ) : hierarchyGroups.length === 0 && usersWithoutManager.length === 0 ? (
              <p className={ui.empty}>Nenhum usuário encontrado.</p>
            ) : (
              <div className={styles.groups}>
                {hierarchyGroups.map(({ root, team }) => (
                  <article key={root.id} className={styles.group} aria-labelledby={`group-${root.id}`}>
                    <header className={styles.groupHeader}>
                      <div>
                        <h3 id={`group-${root.id}`} className={styles.groupName}>{root.name}</h3>
                        <p className={styles.groupMeta}>
                          {ROLE_LABELS[root.role] || root.role}
                          {' · '}
                          {root.email}
                        </p>
                      </div>
                      <button
                        type="button"
                        className={`${ui.button} ${ui.buttonSmall}`}
                        disabled={isSubmitting}
                        aria-label={`Editar ${root.name}`}
                        onClick={() => setEditingUserId(root.id)}
                      >
                        Editar
                      </button>
                      {canDeactivate(root) && (
                        <button
                          type="button"
                          className={`${ui.buttonDanger} ${ui.buttonSmall}`}
                          disabled={isSubmitting}
                          aria-label={`Desativar ${root.name}`}
                          onClick={() => onDeactivate(root)}
                        >
                          Desativar
                        </button>
                      )}
                    </header>

                    {team.length === 0 ? (
                      <p className={ui.empty}>Nenhum usuário vinculado abaixo deste responsável.</p>
                    ) : (
                      <UserTable
                        users={team}
                        managers={managers}
                        isAdmin={isAdmin}
                        isSubmitting={isSubmitting}
                        onEdit={setEditingUserId}
                        onAssignManager={onAssignManager}
                        canDeactivate={canDeactivate}
                        onDeactivate={onDeactivate}
                      />
                    )}
                  </article>
                ))}

                {usersWithoutManager.length > 0 && (
                  <article className={styles.group} aria-labelledby="group-without-manager">
                    <header className={styles.groupHeader}>
                      <div>
                        <h3 id="group-without-manager" className={styles.groupName}>Sem responsável</h3>
                        <p className={styles.groupMeta}>Usuários da sua árvore sem gestor vinculado</p>
                      </div>
                    </header>
                    <UserTable
                      users={usersWithoutManager}
                      managers={managers}
                      isAdmin={isAdmin}
                      isSubmitting={isSubmitting}
                      onEdit={setEditingUserId}
                      onAssignManager={onAssignManager}
                      canDeactivate={canDeactivate}
                      onDeactivate={onDeactivate}
                    />
                  </article>
                )}
              </div>
            )}
          </section>

          {deactivatedUsers.length > 0 && (
            <section className={ui.panel} aria-labelledby="deactivated-title">
              <div className={ui.panelHeader}>
                <div>
                  <h2 id="deactivated-title" className={ui.panelTitle}>Desativados</h2>
                  <p className={ui.panelSubtitle}>Sem acesso ao sistema; o histórico de ponto continua guardado.</p>
                </div>
              </div>
              <div className={ui.tableWrap}>
                <table className={`${ui.table} ${styles.table}`}>
                  <thead>
                    <tr>
                      <th scope="col">Nome</th>
                      <th scope="col">E-mail</th>
                      <th scope="col">Papel</th>
                      <th scope="col">Desativado em</th>
                      {isAdmin && <th scope="col"><span className={ui.visuallyHidden}>Ações</span></th>}
                    </tr>
                  </thead>
                  <tbody>
                    {deactivatedUsers.map((user) => (
                      <tr key={user.id}>
                        <th scope="row" className={styles.nameCell}>{user.name}</th>
                        <td className={ui.muted}>{user.email}</td>
                        <td>{ROLE_LABELS[user.role] || user.role}</td>
                        <td className={ui.duration}>{formatInstantDate(user.deactivatedAt)}</td>
                        {isAdmin && (
                          <td className={styles.actionsCell}>
                            <button
                              type="button"
                              className={`${ui.button} ${ui.buttonSmall}`}
                              disabled={isSubmitting}
                              aria-label={`Reativar ${user.name}`}
                              onClick={() => void setUserActive(user.id, true)}
                            >
                              Reativar
                            </button>
                          </td>
                        )}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          )}
        </div>
      </main>
    </MainLayout>
  )
}

export default UsersPage
