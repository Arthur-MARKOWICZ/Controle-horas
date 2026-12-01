import { useState } from 'react'
import { KeyboardAvoidingView, Platform, StyleSheet } from 'react-native'
import { Controller, useForm } from 'react-hook-form'
import { useAuth } from '../contexts/AuthContext'
import { useTheme } from '../contexts/ThemeContext'
import { errorMessage } from '../utils/errorMessage'
import { AppText, Button, Card, Field, Notice, Title } from '../components/Ui'
import { Screen } from '../components/Screen'
import { AuthBoard } from './LoginScreen'

export default function RegisterScreen({ navigation }) {
  const { register: signUp } = useAuth()
  const { theme } = useTheme()
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const { control, handleSubmit, formState: { errors } } = useForm({ defaultValues: { name: '', email: '', password: '' } })
  const submit = async (values) => {
    try {
      setLoading(true)
      setError('')
      await signUp(values)
    } catch (err) {
      setError(errorMessage(err, 'Não foi possível criar a conta.'))
    } finally {
      setLoading(false)
    }
  }
  return (
    <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} style={{ flex: 1, backgroundColor: theme.ground }}>
      <Screen>
        <AuthBoard />
        <Title subtitle="A nova conta será administradora da empresa. Depois, em Usuários, você cria gestores e usuários da sua equipe.">Criar conta</Title>
        <Card>
          <Controller control={control} name="name" rules={{ required: 'Informe seu nome.' }} render={({ field: { onChange, value } }) => <Field label="Nome" value={value} onChangeText={onChange} error={errors.name?.message} />} />
          <Controller control={control} name="email" rules={{ required: 'Informe o e-mail.' }} render={({ field: { onChange, value } }) => <Field label="E-mail" value={value} onChangeText={onChange} keyboardType="email-address" autoCapitalize="none" error={errors.email?.message} />} />
          <Controller control={control} name="password" rules={{ required: 'Informe a senha.', minLength: { value: 8, message: 'Mínimo de 8 caracteres.' }, pattern: { value: /^(?=.*[A-Za-z])(?=.*\d).+$/, message: 'Use ao menos uma letra e um número.' } }} render={({ field: { onChange, value } }) => <Field label="Senha" value={value} onChangeText={onChange} secureTextEntry error={errors.password?.message} />} />
          <Notice message={error} />
          <Button title={loading ? 'Criando...' : 'Criar conta'} disabled={loading} onPress={handleSubmit(submit)} />
        </Card>
        {navigation && <AppText variant="strong" tone="link" accessibilityRole="link" onPress={() => navigation.goBack()} style={styles.link}>Já tenho conta</AppText>}
      </Screen>
    </KeyboardAvoidingView>
  )
}

const styles = StyleSheet.create({
  link: { textAlign: 'center', paddingVertical: 8 },
})
