import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { useForm } from 'react-hook-form'
import { requestPasswordReset, resetPassword } from '../../services/authService'
import { getErrorMessage } from '../../utils/errorMessage'
import ui from '../../styles/ui.module.css'
import styles from '../authForms.module.css'

interface RequestForm { email: string }
interface ResetForm { newPassword: string; confirmation: string }

function inputClass(hasError: boolean) {
  return `${ui.input} ${hasError ? ui.inputError : ''}`
}

function ResetPasswordPage() {
  const [params] = useSearchParams()
  const token = params.get('token')
  const [message, setMessage] = useState('')
  const [submitError, setSubmitError] = useState('')
  const request = useForm<RequestForm>()
  const reset = useForm<ResetForm>()
  const newPassword = reset.watch('newPassword')

  const submitRequest = async ({ email }: RequestForm) => {
    setMessage('')
    setSubmitError('')
    try {
      const response = await requestPasswordReset(email)
      setMessage(response.message)
    } catch (error) {
      setSubmitError(await getErrorMessage(error, 'Não foi possível solicitar a redefinição.'))
    }
  }

  const submitReset = async ({ newPassword: password }: ResetForm) => {
    setMessage('')
    setSubmitError('')
    try {
      const response = await resetPassword(token || '', password)
      setMessage(`${response.message} Agora você já pode entrar.`)
    } catch (error) {
      setSubmitError(await getErrorMessage(error, 'Não foi possível redefinir a senha.'))
    }
  }

  const feedback = (
    <>
      {submitError && <p className={`${ui.alert} ${styles.alert}`} role="alert">{submitError}</p>}
      {message && <p className={ui.success} role="status">{message}</p>}
    </>
  )

  const footer = (
    <div className={styles.links}>
      <p><Link to="/login">Voltar para entrar</Link></p>
    </div>
  )

  if (!token) {
    const { errors, isSubmitting } = request.formState
    return (
      <>
        <header className={styles.header}>
          <h1 className={ui.pageTitle}>Redefinir senha</h1>
          <p className={ui.pageSubtitle}>Informe seu e-mail e enviaremos um link para redefinir sua senha.</p>
        </header>
        <form className={ui.form} onSubmit={request.handleSubmit(submitRequest)} noValidate>
          <div className={ui.field}>
            <label className={ui.label} htmlFor="resetEmail">E-mail</label>
            <input
              id="resetEmail"
              type="email"
              autoComplete="email"
              className={inputClass(Boolean(errors.email))}
              aria-invalid={Boolean(errors.email)}
              {...request.register('email', {
                required: 'Informe seu e-mail.',
                pattern: { value: /^[^\s@]+@[^\s@]+\.[^\s@]+$/, message: 'Informe um e-mail válido.' },
              })}
            />
            {errors.email && <p className={ui.fieldError}>{errors.email.message}</p>}
          </div>
          {feedback}
          <button className={`${ui.buttonPrimary} ${styles.submit}`} disabled={isSubmitting} type="submit">
            {isSubmitting ? 'Enviando...' : 'Enviar link'}
          </button>
        </form>
        {footer}
      </>
    )
  }

  const { errors, isSubmitting } = reset.formState
  return (
    <>
      <header className={styles.header}>
        <h1 className={ui.pageTitle}>Definir nova senha</h1>
        <p className={ui.pageSubtitle}>Use ao menos 8 caracteres, com letras e números.</p>
      </header>
      <form className={ui.form} onSubmit={reset.handleSubmit(submitReset)} noValidate>
        <div className={ui.field}>
          <label className={ui.label} htmlFor="resetNewPassword">Nova senha</label>
          <input
            id="resetNewPassword"
            type="password"
            autoComplete="new-password"
            className={inputClass(Boolean(errors.newPassword))}
            aria-invalid={Boolean(errors.newPassword)}
            {...reset.register('newPassword', {
              required: 'Informe a nova senha.',
              minLength: { value: 8, message: 'Use ao menos 8 caracteres.' },
              pattern: { value: /^(?=.*[A-Za-z])(?=.*\d).+$/, message: 'Use pelo menos uma letra e um número.' },
            })}
          />
          {errors.newPassword && <p className={ui.fieldError}>{errors.newPassword.message}</p>}
        </div>
        <div className={ui.field}>
          <label className={ui.label} htmlFor="resetConfirmation">Confirmar nova senha</label>
          <input
            id="resetConfirmation"
            type="password"
            autoComplete="new-password"
            className={inputClass(Boolean(errors.confirmation))}
            aria-invalid={Boolean(errors.confirmation)}
            {...reset.register('confirmation', {
              required: 'Confirme a nova senha.',
              validate: (value) => value === newPassword || 'As senhas não coincidem.',
            })}
          />
          {errors.confirmation && <p className={ui.fieldError}>{errors.confirmation.message}</p>}
        </div>
        {feedback}
        <button className={`${ui.buttonPrimary} ${styles.submit}`} disabled={isSubmitting} type="submit">
          {isSubmitting ? 'Redefinindo...' : 'Redefinir senha'}
        </button>
      </form>
      {footer}
    </>
  )
}

export default ResetPasswordPage
