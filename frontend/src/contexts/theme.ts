export const THEMES = ['light', 'dark', 'graphite'] as const
export type Theme = (typeof THEMES)[number]
export const THEME_LABELS: Record<Theme, string> = { light: 'Claro', dark: 'Noturno', graphite: 'Grafite' }

export function isTheme(value: unknown): value is Theme {
  return typeof value === 'string' && (THEMES as readonly string[]).includes(value)
}
