import AsyncStorage from '@react-native-async-storage/async-storage'
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { THEMES, themes } from '../styles/theme'

const ThemeContext = createContext(null)
const THEME_KEY = 'controle_horas_theme'

export function ThemeProvider({ children }) {
  const [themeName, setThemeName] = useState('light')
  useEffect(() => { AsyncStorage.getItem(THEME_KEY).then((value) => { if (THEMES.includes(value)) setThemeName(value) }) }, [])
  const setTheme = useCallback((name) => {
    if (!THEMES.includes(name)) return
    setThemeName(name)
    AsyncStorage.setItem(THEME_KEY, name)
  }, [])
  const value = useMemo(() => ({ themeName, theme: themes[themeName], isDark: themeName !== 'light', setTheme }), [themeName, setTheme])
  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}

export function useTheme() { const context = useContext(ThemeContext); if (!context) throw new Error('useTheme must be used within ThemeProvider'); return context }
