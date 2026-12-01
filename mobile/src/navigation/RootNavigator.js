import { NavigationContainer, DefaultTheme } from '@react-navigation/native'
import { createNativeStackNavigator } from '@react-navigation/native-stack'
import { createBottomTabNavigator } from '@react-navigation/bottom-tabs'
import MaterialCommunityIcons from '@expo/vector-icons/MaterialCommunityIcons'
import { ActivityIndicator, View } from 'react-native'
import { useAuth } from '../contexts/AuthContext'
import { useTheme } from '../contexts/ThemeContext'
import { fonts } from '../styles/theme'
import LoginScreen from '../screens/LoginScreen'
import RegisterScreen from '../screens/RegisterScreen'
import DashboardScreen from '../screens/DashboardScreen'
import HistoryScreen from '../screens/HistoryScreen'
import ScheduleScreen from '../screens/ScheduleScreen'
import MoreScreen from '../screens/MoreScreen'
import UsersScreen from '../screens/UsersScreen'
import ImportScreen from '../screens/ImportScreen'
import WorkLogAdjustmentsScreen from '../screens/WorkLogAdjustmentsScreen'
import OutsideScheduleWorkDaysScreen from '../screens/OutsideScheduleWorkDaysScreen'

const Stack = createNativeStackNavigator(); const Tabs = createBottomTabNavigator()
const tabIcons = { Hoje: 'calendar-today', Histórico: 'history', Jornada: 'clock-outline', Mais: 'dots-horizontal-circle-outline' }
const headerOptions = (theme) => ({ headerStyle: { backgroundColor: theme.bar }, headerTintColor: theme.barInk, headerTitleStyle: { fontFamily: fonts.bold }, headerShadowVisible: false })
function TabsNavigator() { const { theme } = useTheme(); return <Tabs.Navigator screenOptions={({ route }) => ({ ...headerOptions(theme), tabBarStyle: { backgroundColor: theme.bar, borderTopColor: theme.barEdge }, tabBarActiveTintColor: theme.barActive, tabBarInactiveTintColor: theme.barMuted, tabBarLabelStyle: { fontFamily: fonts.semibold }, tabBarIcon: ({ color, size }) => <MaterialCommunityIcons name={tabIcons[route.name]} color={color} size={size} /> })}><Tabs.Screen name="Hoje" component={DashboardScreen} /><Tabs.Screen name="Histórico" component={HistoryScreen} /><Tabs.Screen name="Jornada" component={ScheduleScreen} /><Tabs.Screen name="Mais" component={MoreScreen} /></Tabs.Navigator> }
function AppStack() { const { theme } = useTheme(); return <Stack.Navigator screenOptions={headerOptions(theme)}><Stack.Screen name="Principal" component={TabsNavigator} options={{ headerShown: false }} /><Stack.Screen name="Usuários" component={UsersScreen} /><Stack.Screen name="Importação" component={ImportScreen} /><Stack.Screen name="Ajustes de ponto" component={WorkLogAdjustmentsScreen} /><Stack.Screen name="Dias fora da jornada" component={OutsideScheduleWorkDaysScreen} /></Stack.Navigator> }
function AuthStack() { return <Stack.Navigator screenOptions={{ headerShown: false }}><Stack.Screen name="Login" component={LoginScreen} /><Stack.Screen name="Cadastro" component={RegisterScreen} /></Stack.Navigator> }
export default function RootNavigator() { const { ready, isAuthenticated } = useAuth(); const { theme } = useTheme(); if (!ready) return <View style={{ flex: 1, justifyContent: 'center', backgroundColor: theme.background }}><ActivityIndicator color={theme.primary} /></View>; return <NavigationContainer theme={{ ...DefaultTheme, colors: { ...DefaultTheme.colors, background: theme.ground, card: theme.bar, text: theme.barInk, primary: theme.primary, border: theme.barEdge } }}><Stack.Navigator screenOptions={{ headerShown: false }}>{isAuthenticated ? <Stack.Screen name="App" component={AppStack} /> : <Stack.Screen name="Autenticação" component={AuthStack} />}</Stack.Navigator></NavigationContainer> }
