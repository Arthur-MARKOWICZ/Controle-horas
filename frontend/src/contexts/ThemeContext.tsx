import { createContext, useEffect, useMemo, useState, type Dispatch, type ReactNode, type SetStateAction } from 'react'

import { isTheme, type Theme } from './theme'

export interface ThemeContextValue { theme: Theme; isDark: boolean; setTheme: Dispatch<SetStateAction<Theme>> }
const ThemeContext = createContext<ThemeContextValue | undefined>(undefined)
const THEME_STORAGE_KEY = 'theme'

const getInitialTheme = (): Theme => {
  if (typeof window === 'undefined') return 'light'
  const stored = localStorage.getItem(THEME_STORAGE_KEY)
  return isTheme(stored) ? stored : 'light'
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setTheme] = useState<Theme>(getInitialTheme)
  useEffect(() => { document.documentElement.dataset.theme = theme; localStorage.setItem(THEME_STORAGE_KEY, theme) }, [theme])
  const value = useMemo(() => ({ theme, isDark: theme !== 'light', setTheme }), [theme])
  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}
export default ThemeContext
