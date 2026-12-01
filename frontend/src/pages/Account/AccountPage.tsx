import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useNavigate } from 'react-router-dom'
import MainLayout from '../../layouts/MainLayout'
import ThemeSwitcher from '../../components/ThemeSwitcher/ThemeSwitcher'
import { changePassword } from '../../services/authService'
import { useAuth } from '../../hooks/useAuth'
import { getErrorMessage } from '../../utils/errorMessage'
import ui from '../../styles/ui.module.css'
import styles from './AccountPage.module.css'

interface PasswordForm { currentPassword: string; newPassword: string; confirmation: string }

const ROLE_LABELS: Record<string, string> = { ADMIN: 'Admin', MANAGER: 'Gestor', USER: 'Colaborador' }

function AccountPage() {
  const navigate = useNavigate()
  const { user, logout } = useAuth()
  const [message, setMessage] = useState('')
  const [submitError, setSubmitError] = useState('')
  const { register, handleSubmit, watch, formState: { errors, isSubmitting } } = useForm<PasswordForm>()
  const newPassword = watch('newPassword')
  const validationError = errors.currentPassword?.message || errors.newPassword?.message || errors.confirmation?.message

  const onSubmit = async ({ currentPassword, newPassword: password }: PasswordForm) => {
    setMessage(''); setSubmitError('')
    try {
      const response = await changePassword({ currentPassword, newPassword: password })
      setMessage(response.message)
      await logout()
      navigate('/login', { replace: true })
    } catch (error) { setSubmitError(await getErrorMessage(error, 'Não foi possível alterar a senha.')) }
  }

  return <MainLayout><main className={`${ui.page} ${styles.page}`}>
    <header className={ui.pageHeader}>
      <div>
        <h1 className={ui.pageTitle}>Minha conta</h1>
        <p className={ui.pageSubtitle}>Seus dados, a aparência do sistema e a sua senha.</p>
      </div>
    </header>

    <div className={ui.stack}>
      {user && <section className={ui.panel} aria-labelledby="account-title">
        <div className={ui.panelHeader}><h2 id="account-title" className={ui.panelTitle}>Dados da conta</h2></div>
        <dl className={styles.details}>
          <div><dt className={ui.label}>Nome</dt><dd>{user.name}</dd></div>
          <div><dt className={ui.label}>E-mail</dt><dd>{user.email}</dd></div>
          <div><dt className={ui.label}>Papel</dt><dd>{ROLE_LABELS[user.role] ?? user.role}</dd></div>
        </dl>
      </section>}

      <section className={ui.panel} aria-labelledby="appearance-title">
        <div className={ui.panelHeader}>
          <div>
            <h2 id="appearance-title" className={ui.panelTitle}>Aparência</h2>
            <p className={ui.panelSubtitle}>Claro é o tema padrão, para o dia no escritório. Noturno escurece mantendo o cobalto; Grafite é um escuro mais neutro.</p>
          </div>
        </div>
        <ThemeSwitcher />
      </section>

      <section className={ui.panel} aria-labelledby="password-title">
        <div className={ui.panelHeader}>
          <div>
            <h2 id="password-title" className={ui.panelTitle}>Alterar senha</h2>
            <p className={ui.panelSubtitle}>Você precisará entrar novamente em todos os dispositivos.</p>
          </div>
        </div>
        <form className={ui.form} onSubmit={handleSubmit(onSubmit)} noValidate>
          <label className={ui.field} htmlFor="currentPassword"><span className={ui.label}>Senha atual</span><input id="currentPassword" className={errors.currentPassword ? `${ui.input} ${ui.inputError}` : ui.input} type="password" autoComplete="current-password" disabled={isSubmitting} {...register('currentPassword', { required: 'Informe sua senha atual.' })} /></label>
          <label className={ui.field} htmlFor="newPassword"><span className={ui.label}>Nova senha</span><input id="newPassword" className={errors.newPassword ? `${ui.input} ${ui.inputError}` : ui.input} type="password" autoComplete="new-password" disabled={isSubmitting} {...register('newPassword', { required: 'Informe a nova senha.', minLength: { value: 8, message: 'Use ao menos 8 caracteres.' }, maxLength: { value: 72, message: 'Use no máximo 72 caracteres.' }, pattern: { value: /^(?=.*[A-Za-z])(?=.*\d).+$/, message: 'Use pelo menos uma letra e um número.' } })} /></label>
          <label className={ui.field} htmlFor="passwordConfirmation"><span className={ui.label}>Confirme a nova senha</span><input id="passwordConfirmation" className={errors.confirmation ? `${ui.input} ${ui.inputError}` : ui.input} type="password" autoComplete="new-password" disabled={isSubmitting} {...register('confirmation', { required: 'Confirme a nova senha.', validate: (value) => value === newPassword || 'As senhas não coincidem.' })} /></label>
          {validationError && <p className={ui.fieldError} role="alert">{validationError}</p>}
          {submitError && <p className={ui.error} role="alert">{submitError}</p>}
          {message && <p className={ui.success} role="status">{message}</p>}
          <div className={ui.formActions}>
            <button className={ui.buttonPrimary} type="submit" disabled={isSubmitting}>{isSubmitting ? 'Alterando…' : 'Alterar senha'}</button>
          </div>
        </form>
      </section>
    </div>
  </main></MainLayout>
}
export default AccountPage
