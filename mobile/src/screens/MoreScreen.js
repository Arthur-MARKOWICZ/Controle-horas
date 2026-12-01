import { useAuth } from '../contexts/AuthContext'
import { AppText, Button, Card, ThemeSwitcher, Title } from '../components/Ui'
import { Screen } from '../components/Screen'

const ROLE_LABELS = { ADMIN: 'Admin', MANAGER: 'Gestor', USER: 'Colaborador' }

export default function MoreScreen({ navigation }) {
  const { user, isAdmin, canManageUsers, logout } = useAuth()
  return (
    <Screen>
      <Title subtitle={user?.email}>{user?.name}</Title>
      <Card>
        <AppText tone="muted">Papel: <AppText variant="strong">{ROLE_LABELS[user?.role] ?? user?.role}</AppText></AppText>
        {canManageUsers && <Button variant="secondary" title="Usuários" onPress={() => navigation.navigate('Usuários')} />}
        {isAdmin && <Button variant="secondary" title="Ajustes de ponto" onPress={() => navigation.navigate('Ajustes de ponto')} />}
        {isAdmin && <Button variant="secondary" title="Importação" onPress={() => navigation.navigate('Importação')} />}
        {isAdmin && <Button variant="secondary" title="Dias fora da jornada" onPress={() => navigation.navigate('Dias fora da jornada')} />}
      </Card>
      <Card>
        <AppText variant="section" accessibilityRole="header">Aparência</AppText>
        <ThemeSwitcher />
      </Card>
      <Button variant="danger" title="Sair" onPress={logout} />
    </Screen>
  )
}
