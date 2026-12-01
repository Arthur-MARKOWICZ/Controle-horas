import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useForm } from 'react-hook-form'
import { useAuth } from '../../hooks/useAuth'
import { getErrorMessage } from '../../utils/errorMessage'
import ui from '../../styles/ui.module.css'
import styles from '../authForms.module.css'

interface LoginFormValues { email: string; password: string }

function LoginPage() {
  const navigate = useNavigate()
  const { login } = useAuth()
  const [submitError, setSubmitError] = useState('')
  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<LoginFormValues>({
    defaultValues: {
      email: '',
      password: '',
    },
  })

  const onSubmit = async (values: LoginFormValues) => {
    setSubmitError('')
    try {
      await login(values)
      navigate('/', { replace: true })
    } catch (error) {
      setSubmitError(await getErrorMessage(error, 'Unable to login'))
    }
  }

  return (
    <>
      <header className={styles.header}>
        <h1 className={ui.pageTitle}>Entrar</h1>
        <p className={ui.pageSubtitle}>Acesse com o e-mail e a senha da sua conta.</p>
      </header>
      <form className={ui.form} onSubmit={handleSubmit(onSubmit)} noValidate>
        <div className={ui.field}>
          <label className={ui.label} htmlFor="email">
            E-mail
          </label>
          <input
            id="email"
            type="email"
            autoComplete="email"
            className={`${ui.input} ${errors.email ? ui.inputError : ''}`}
            aria-invalid={Boolean(errors.email)}
            {...register('email', {
              required: 'E-mail é obrigatório',
              pattern: {
                value: /^[^\s@]+@[^\s@]+\.[^\s@]+$/,
                message: 'Informe um e-mail válido',
              },
            })}
          />
          {errors.email && <p className={ui.fieldError}>{errors.email.message}</p>}
        </div>

        <div className={ui.field}>
          <label className={ui.label} htmlFor="password">
            Senha
          </label>
          <input
            id="password"
            type="password"
            autoComplete="current-password"
            className={`${ui.input} ${errors.password ? ui.inputError : ''}`}
            aria-invalid={Boolean(errors.password)}
            {...register('password', {
              required: 'Senha é obrigatória',
              maxLength: {
                value: 72,
                message: 'A senha deve ter no máximo 72 caracteres',
              },
            })}
          />
          {errors.password && <p className={ui.fieldError}>{errors.password.message}</p>}
        </div>

        {submitError && (
          <p className={`${ui.alert} ${styles.alert}`} role="alert">
            {submitError}
          </p>
        )}

        <button className={`${ui.buttonPrimary} ${styles.submit}`} type="submit" disabled={isSubmitting}>
          {isSubmitting ? 'Entrando...' : 'Entrar'}
        </button>
      </form>

      <div className={styles.links}>
        <p><Link to="/reset-password">Esqueceu a senha?</Link></p>
        <p>
          Não tem conta?
          {' '}
          <Link to="/register">Cadastre-se</Link>
        </p>
      </div>
    </>
  )
}

export default LoginPage
