import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useForm } from 'react-hook-form'
import { useAuth } from '../../hooks/useAuth'
import { getErrorMessage } from '../../utils/errorMessage'
import ui from '../../styles/ui.module.css'
import styles from '../authForms.module.css'

interface RegisterFormValues { name: string; email: string; password: string }

function RegisterPage() {
  const navigate = useNavigate()
  const { register: registerUser } = useAuth()
  const [submitError, setSubmitError] = useState('')
  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<RegisterFormValues>({
    defaultValues: {
      name: '',
      email: '',
      password: '',
    },
  })

  const onSubmit = async (values: RegisterFormValues) => {
    setSubmitError('')
    try {
      await registerUser(values)
      navigate('/', { replace: true })
    } catch (error) {
      setSubmitError(await getErrorMessage(error, 'Unable to register'))
    }
  }

  return (
    <>
      <header className={styles.header}>
        <h1 className={ui.pageTitle}>Criar conta</h1>
        <p className={ui.pageSubtitle}>
          Contas criadas por aqui são Admin por padrão. Depois, em Usuários, você cria gestores e usuários da sua equipe.
        </p>
      </header>
      <form className={ui.form} onSubmit={handleSubmit(onSubmit)} noValidate>
        <div className={ui.field}>
          <label className={ui.label} htmlFor="name">
            Nome
          </label>
          <input
            id="name"
            type="text"
            autoComplete="name"
            className={`${ui.input} ${errors.name ? ui.inputError : ''}`}
            aria-invalid={Boolean(errors.name)}
            {...register('name', {
              required: 'Nome é obrigatório',
              maxLength: {
                value: 120,
                message: 'Nome deve ter no máximo 120 caracteres',
              },
            })}
          />
          {errors.name && <p className={ui.fieldError}>{errors.name.message}</p>}
        </div>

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
            autoComplete="new-password"
            className={`${ui.input} ${errors.password ? ui.inputError : ''}`}
            aria-invalid={Boolean(errors.password)}
            {...register('password', {
              required: 'Senha é obrigatória',
              minLength: {
                value: 8,
                message: 'A senha deve ter no mínimo 8 caracteres',
              },
              maxLength: {
                value: 72,
                message: 'A senha deve ter no máximo 72 caracteres',
              },
              pattern: {
                value: /^(?=.*[A-Za-z])(?=.*\d).+$/,
                message: 'A senha deve conter pelo menos uma letra e um número',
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
          {isSubmitting ? 'Criando conta...' : 'Cadastrar'}
        </button>
      </form>

      <div className={styles.links}>
        <p>
          Já tem conta?
          {' '}
          <Link to="/login">Entrar</Link>
        </p>
      </div>
    </>
  )
}

export default RegisterPage
