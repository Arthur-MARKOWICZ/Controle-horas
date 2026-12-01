import { useEffect, useState } from 'react'
import { Alert, KeyboardAvoidingView, Platform, StyleSheet, Switch, View } from 'react-native'
import { useSafeAreaInsets } from 'react-native-safe-area-context'
import { useForm, Controller } from 'react-hook-form'
import { useAuth } from '../contexts/AuthContext'
import { useTheme } from '../contexts/ThemeContext'
import { errorMessage } from '../utils/errorMessage'
import { AppText, Button, Card, Field, FlapNumber, Notice, Title } from '../components/Ui'
import { Screen } from '../components/Screen'
import {
  canUseBiometrics,
  consumeBiometricMigrationNotice,
  readBiometricMetadata,
  readRememberedEmail,
  saveRememberedEmail,
} from '../services/localCredentialsService'

const CLOCK_REFRESH_MS = 15_000
const clockFormatter = new Intl.DateTimeFormat('pt-BR', { timeZone: 'America/Sao_Paulo', hour: '2-digit', minute: '2-digit', hour12: false })

function useSaoPauloClock() {
  const [now, setNow] = useState(() => clockFormatter.format(new Date()))
  useEffect(() => {
    const timer = setInterval(() => setNow(clockFormatter.format(new Date())), CLOCK_REFRESH_MS)
    return () => clearInterval(timer)
  }, [])
  return now
}

/** Faixa cobalto do topo das telas de autenticação: nome do app e hora atual de Brasília em plaquetas. */
export function AuthBoard() {
  const { theme } = useTheme()
  const insets = useSafeAreaInsets()
  const now = useSaoPauloClock()
  return (
    <View style={[styles.board, { backgroundColor: theme.board, paddingTop: insets.top + 20 }]}>
      <AppText variant="section" style={{ color: theme.tileInk }}>Controle de horas</AppText>
      <View style={styles.clock}>
        <AppText variant="label" style={{ color: theme.boardLabel }}>Agora em Brasília</AppText>
        <FlapNumber value={now} />
      </View>
    </View>
  )
}

export default function LoginScreen({ navigation }) {
  const { login, loginWithBiometrics, enableBiometricLogin, isBiometricLoginAvailable } = useAuth()
  const { theme } = useTheme()
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [rememberEmail, setRememberEmail] = useState(false)
  const [biometricAvailable, setBiometricAvailable] = useState(false)
  const [migrationNotice, setMigrationNotice] = useState('')
  const { control, getValues, handleSubmit, setValue, formState: { errors } } = useForm({ defaultValues: { email: '', password: '' } })
  useEffect(() => {
    Promise.all([readRememberedEmail(), readBiometricMetadata(), isBiometricLoginAvailable(), consumeBiometricMigrationNotice()])
      .then(([rememberedEmail, metadata, available, migrated]) => {
        const email = metadata?.email || rememberedEmail
        setValue('email', email)
        setRememberEmail(Boolean(rememberedEmail))
        setBiometricAvailable(available)
        if (migrated) setMigrationNotice('A segurança da biometria foi atualizada. Entre com a senha uma vez e ative-a novamente.')
      })
      .catch(() => {})
  }, [isBiometricLoginAvailable, setValue])
  const offerBiometricLogin = () => Alert.alert(
    'Ativar login rápido?',
    'Use sua digital ou Face ID para entrar mais rápido neste dispositivo.',
    [
      { text: 'Agora não', style: 'cancel' },
      {
        text: 'Ativar',
        onPress: async () => {
          try {
            await enableBiometricLogin()
            setBiometricAvailable(true)
          } catch (err) {
            setError(errorMessage(err, 'Não foi possível ativar o login biométrico.'))
          }
        },
      },
    ],
  )
  const submit = async (values) => {
    try {
      setLoading(true)
      setError('')
      await login(values)
      await saveRememberedEmail(values.email, rememberEmail)
      if (!(await isBiometricLoginAvailable()) && await canUseBiometrics()) offerBiometricLogin()
    } catch (err) {
      setError(errorMessage(err, 'Não foi possível entrar.'))
    } finally {
      setLoading(false)
    }
  }
  const biometricLogin = async (values) => {
    try {
      setLoading(true)
      setError('')
      if (!values.email?.trim()) throw new Error('Informe o e-mail.')
      await loginWithBiometrics(values.email)
    } catch (err) {
      setError(errorMessage(err, 'A autenticação biométrica não foi concluída.'))
    } finally {
      setLoading(false)
    }
  }
  return (
    <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} style={{ flex: 1, backgroundColor: theme.ground }}>
      <Screen>
        <AuthBoard />
        <Title subtitle="Acesse com o e-mail e a senha da sua conta.">Entrar</Title>
        <Card>
          <Controller control={control} name="email" rules={{ required: 'Informe o e-mail.' }} render={({ field: { onChange, value } }) => <Field label="E-mail" value={value} onChangeText={onChange} keyboardType="email-address" autoCapitalize="none" error={errors.email?.message} />} />
          <Controller control={control} name="password" rules={{ required: 'Informe a senha.' }} render={({ field: { onChange, value } }) => <Field label="Senha" value={value} onChangeText={onChange} secureTextEntry error={errors.password?.message} />} />
          <View style={styles.switchRow}>
            <AppText>Lembrar e-mail</AppText>
            <Switch value={rememberEmail} onValueChange={setRememberEmail} disabled={loading} trackColor={{ true: theme.primary }} />
          </View>
          <Notice message={migrationNotice} type="info" />
          <Notice message={error} />
          <Button title={loading ? 'Entrando...' : 'Entrar'} disabled={loading} onPress={handleSubmit(submit)} />
          {biometricAvailable && <Button variant="secondary" title="Entrar com digital ou Face ID" disabled={loading} onPress={() => biometricLogin({ email: getValues('email') })} />}
        </Card>
        <AppText variant="strong" tone="link" accessibilityRole="link" onPress={() => navigation.navigate('Cadastro')} style={styles.link}>Criar uma conta</AppText>
      </Screen>
    </KeyboardAvoidingView>
  )
}

const styles = StyleSheet.create({
  // A faixa encosta nas bordas da tela, anulando o padding de 16 do Screen.
  board: { marginTop: -16, marginHorizontal: -16, paddingHorizontal: 16, paddingBottom: 20, gap: 16 },
  clock: { gap: 8 },
  switchRow: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  link: { textAlign: 'center', paddingVertical: 8 },
})
