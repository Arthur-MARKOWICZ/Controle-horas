import { StatusBar } from 'expo-status-bar'
import { useFonts, LibreFranklin_400Regular, LibreFranklin_600SemiBold, LibreFranklin_700Bold } from '@expo-google-fonts/libre-franklin'
import { OverpassMono_500Medium, OverpassMono_700Bold } from '@expo-google-fonts/overpass-mono'
import { SafeAreaProvider } from 'react-native-safe-area-context'
import { AuthProvider } from './src/contexts/AuthContext'
import { ThemeProvider, useTheme } from './src/contexts/ThemeContext'
import RootNavigator from './src/navigation/RootNavigator'

function Application() {
  const { theme } = useTheme()
  return <><StatusBar style={theme.statusBar} /><RootNavigator /></>
}

export default function App() {
  const [fontsLoaded, fontError] = useFonts({ LibreFranklin_400Regular, LibreFranklin_600SemiBold, LibreFranklin_700Bold, OverpassMono_500Medium, OverpassMono_700Bold })
  if (!fontsLoaded && !fontError) return null
  return (
    <SafeAreaProvider>
      <ThemeProvider><AuthProvider><Application /></AuthProvider></ThemeProvider>
    </SafeAreaProvider>
  )
}
