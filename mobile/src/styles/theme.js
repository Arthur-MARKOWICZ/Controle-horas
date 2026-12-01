// Tokens do DESIGN.md (raiz do repositório). Telas usam só estas chaves, nunca hex direto.
// As chaves antigas (background, text, border, danger...) continuam como apelidos dos papéis novos.

export const THEMES = ['light', 'dark', 'graphite']
export const THEME_LABELS = { light: 'Claro', dark: 'Noturno', graphite: 'Grafite' }

export const fonts = {
  regular: 'LibreFranklin_400Regular',
  semibold: 'LibreFranklin_600SemiBold',
  bold: 'LibreFranklin_700Bold',
  timeMedium: 'OverpassMono_500Medium',
  time: 'OverpassMono_700Bold',
}

export const radius = { tile: 3, control: 6, panel: 8 }
export const spacing = { xs: 4, sm: 8, md: 16, lg: 24, xl: 32 }

function withAliases(palette) {
  return {
    ...palette,
    background: palette.ground,
    text: palette.ink,
    border: palette.line,
    primaryText: palette.onPrimary,
    danger: palette.late,
    dangerBackground: palette.lateBackground,
    warning: palette.ink,
    warningBackground: palette.noticeBackground,
    successBackground: palette.noticeBackground,
  }
}

export const lightTheme = withAliases({
  name: 'light', statusBar: 'dark',
  ground: '#f5f6f8', surface: '#ffffff', ink: '#0b1a3a', muted: '#56617a', line: '#dfe3ea', lineStrong: '#0033a0',
  bar: '#ffffff', barInk: '#0b1a3a', barMuted: '#45516b', barEdge: '#d5d9e2', barActive: '#0033a0',
  brand: '#0033a0', primary: '#0033a0', primaryPressed: '#00287d', onPrimary: '#ffffff', link: '#0033a0',
  board: '#0033a0', boardEdge: '#2a52b3', boardLabel: '#b8c8ef', tile: '#00287d', tileInk: '#ffffff', tileSeam: '#001b57',
  boardNegative: '#ffb0a3', boardPositive: '#b6f0c4',
  late: '#d0342c', lateBackground: '#fdecea', noticeBackground: '#e6edfb', success: '#1c7c4a',
})

export const darkTheme = withAliases({
  name: 'dark', statusBar: 'light',
  ground: '#0b1328', surface: '#111b35', ink: '#e6ecfa', muted: '#93a0bf', line: '#1f2b4a', lineStrong: '#3a4a72',
  bar: '#070d1d', barInk: '#e6ecfa', barMuted: '#8d9bbd', barEdge: '#16203a', barActive: '#8fb0ff',
  brand: '#8fb0ff', primary: '#8fb0ff', primaryPressed: '#b3caff', onPrimary: '#0b1328', link: '#8fb0ff',
  board: '#0033a0', boardEdge: '#2a52b3', boardLabel: '#b8c8ef', tile: '#00287d', tileInk: '#ffffff', tileSeam: '#001b57',
  boardNegative: '#ffb0a3', boardPositive: '#b6f0c4',
  late: '#ff8a7a', lateBackground: '#3a1c22', noticeBackground: '#16264f', success: '#8fdc9f',
})

export const graphiteTheme = withAliases({
  name: 'graphite', statusBar: 'light',
  ground: '#16181c', surface: '#1e2126', ink: '#e8e9ec', muted: '#9a9ea7', line: '#2d3138', lineStrong: '#4a505a',
  bar: '#101215', barInk: '#e8e9ec', barMuted: '#8e929b', barEdge: '#23262c', barActive: '#8fb0ff',
  brand: '#8fb0ff', primary: '#3560f0', primaryPressed: '#2a4fd0', onPrimary: '#ffffff', link: '#8fb0ff',
  board: '#1d2a4d', boardEdge: '#2c3b66', boardLabel: '#aab8dc', tile: '#0f1a3a', tileInk: '#dbe5ff', tileSeam: '#070d22',
  boardNegative: '#ff8a7a', boardPositive: '#8fdc9f',
  late: '#ff7b66', lateBackground: '#3a1d1b', noticeBackground: '#1d2a4d', success: '#8fdc9f',
})

export const themes = { light: lightTheme, dark: darkTheme, graphite: graphiteTheme }
