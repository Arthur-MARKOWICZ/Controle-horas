import { ActivityIndicator, Pressable, StyleSheet, Text, TextInput, View } from 'react-native'
import { useTheme } from '../contexts/ThemeContext'
import { THEMES, THEME_LABELS, fonts, radius, spacing } from '../styles/theme'

// Primitivas do DESIGN.md. Toda tela compõe estas peças; nada de cor ou fonte solta.

const TEXT_VARIANTS = {
  body: { fontFamily: fonts.regular, fontSize: 15, lineHeight: 22 },
  strong: { fontFamily: fonts.semibold, fontSize: 15, lineHeight: 22 },
  small: { fontFamily: fonts.regular, fontSize: 13, lineHeight: 18 },
  title: { fontFamily: fonts.bold, fontSize: 24, lineHeight: 29, letterSpacing: -0.4 },
  section: { fontFamily: fonts.bold, fontSize: 16, lineHeight: 21 },
  label: { fontFamily: fonts.bold, fontSize: 11, lineHeight: 14, letterSpacing: 1.1, textTransform: 'uppercase' },
}

/** Texto do app. variant: body | strong | small | title | section | label; tone: ink | muted | late | success | link */
export function AppText({ variant = 'body', tone = 'ink', style, ...props }) {
  const { theme } = useTheme()
  return <Text style={[TEXT_VARIANTS[variant], { color: theme[tone] ?? theme.ink }, style]} {...props} />
}

/** Horário ou duração: sempre Overpass Mono tabular. late pinta de vermelho; waiting deixa apagado. */
export function TimeText({ children, late, waiting, size = 16, style, ...props }) {
  const { theme } = useTheme()
  const color = late ? theme.late : waiting ? theme.muted : theme.ink
  return <Text style={[{ fontFamily: waiting ? fonts.timeMedium : fonts.time, fontSize: size, color, fontVariant: ['tabular-nums'] }, style]} {...props}>{children}</Text>
}

/** Plaqueta de virar: um dígito por plaqueta, separadores soltos. tone: neutral | negative | positive */
export function FlapNumber({ value, tone = 'neutral', size = 'md' }) {
  const { theme } = useTheme()
  const large = size === 'lg'
  const digitColor = tone === 'negative' ? theme.boardNegative : tone === 'positive' ? theme.boardPositive : theme.tileInk
  const tileStyle = { width: large ? 30 : 22, height: large ? 44 : 34, borderRadius: radius.tile, backgroundColor: theme.tile }
  const fontSize = large ? 30 : 22
  return (
    <View accessible accessibilityLabel={value} style={styles.flaps}>
      {[...String(value)].map((character, index) => /\d/.test(character)
        ? <View key={`${index}-${character}`} style={[styles.tile, tileStyle]}><Text style={{ fontFamily: fonts.time, fontSize, color: digitColor }}>{character}</Text><View style={[styles.seam, { backgroundColor: theme.tileSeam }]} /></View>
        : <Text key={`${index}-${character}`} style={{ fontFamily: fonts.time, fontSize, color: theme.boardLabel, paddingHorizontal: 1 }}>{character === '-' ? '−' : character}</Text>)}
    </View>
  )
}

/** Contêiner de tabela/formulário: superfície + borda de 1px, sem sombra. */
export function Card({ children, style }) {
  const { theme } = useTheme()
  return <View style={[styles.card, { backgroundColor: theme.surface, borderColor: theme.line }, style]}>{children}</View>
}

/** variant: primary | secondary | danger */
export function Button({ title, onPress, disabled, variant = 'primary', accessibilityLabel }) {
  const { theme } = useTheme()
  const palette = {
    primary: { backgroundColor: theme.primary, borderColor: theme.primary, color: theme.onPrimary },
    secondary: { backgroundColor: theme.surface, borderColor: theme.lineStrong, color: theme.ink },
    danger: { backgroundColor: theme.surface, borderColor: theme.late, color: theme.late },
  }[variant]
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={accessibilityLabel} accessibilityState={{ disabled: Boolean(disabled) }} disabled={disabled} onPress={onPress}
      style={({ pressed }) => [styles.button, { backgroundColor: pressed && variant === 'primary' ? theme.primaryPressed : pressed ? theme.noticeBackground : palette.backgroundColor, borderColor: palette.borderColor, opacity: disabled ? 0.5 : 1 }]}>
      <Text style={{ fontFamily: fonts.semibold, fontSize: 15, color: palette.color }}>{title}</Text>
    </Pressable>
  )
}

export function Field({ label, error, accessibilityLabel, time, ...props }) {
  const { theme } = useTheme()
  return (
    <View style={styles.field}>
      <AppText variant="strong" style={styles.fieldLabel}>{label}</AppText>
      <TextInput accessibilityLabel={accessibilityLabel || label} placeholderTextColor={theme.muted} selectionColor={theme.primary}
        style={[styles.input, { color: theme.ink, backgroundColor: theme.surface, borderColor: error ? theme.late : theme.lineStrong, fontFamily: time ? fonts.time : fonts.regular }]} {...props} />
      {error && <AppText variant="small" tone="late">{error}</AppText>}
    </View>
  )
}

/** type: error | success | info */
export function Notice({ message, type = 'error' }) {
  const { theme } = useTheme()
  if (!message) return null
  const isError = type === 'error'
  const backgroundColor = isError ? theme.lateBackground : theme.noticeBackground
  return <View accessibilityRole={isError ? 'alert' : 'text'} style={[styles.notice, { backgroundColor }]}><AppText tone={isError ? 'late' : type === 'success' ? 'success' : 'ink'}>{message}</AppText></View>
}

export function Loading() {
  const { theme } = useTheme()
  return <View style={styles.loading}><ActivityIndicator color={theme.primary} /><AppText tone="muted">Carregando...</AppText></View>
}

export function Title({ children, subtitle }) {
  return <View style={styles.title}><AppText variant="title" accessibilityRole="header">{children}</AppText>{subtitle ? <AppText tone="muted">{subtitle}</AppText> : null}</View>
}

/** Linha de tabela: rótulo/valor alinhados, divisória de 1px. */
export function Row({ children, style }) {
  const { theme } = useTheme()
  return <View style={[styles.row, { borderBottomColor: theme.line }, style]}>{children}</View>
}

export function ThemeSwitcher() {
  const { theme, themeName, setTheme } = useTheme()
  return (
    <View accessibilityRole="radiogroup" accessibilityLabel="Tema" style={[styles.switcher, { borderColor: theme.line }]}>
      {THEMES.map((name) => {
        const active = name === themeName
        return (
          <Pressable key={name} accessibilityRole="radio" accessibilityState={{ checked: active }} onPress={() => setTheme(name)}
            style={[styles.switcherOption, active && { backgroundColor: theme.primary }]}>
            <Text style={{ fontFamily: fonts.semibold, fontSize: 13, color: active ? theme.onPrimary : theme.muted }}>{THEME_LABELS[name]}</Text>
          </Pressable>
        )
      })}
    </View>
  )
}

export function Pagination({ pagination, onPageChange, disabled }) {
  if (!pagination || pagination.total <= pagination.limit) return null
  const first = pagination.offset + 1
  const last = Math.min(pagination.offset + pagination.limit, pagination.total)
  const hasPrevious = pagination.offset > 0
  const hasNext = pagination.offset + pagination.limit < pagination.total
  return (
    <View style={styles.pagination}>
      <AppText tone="muted">{first}–{last} de {pagination.total}</AppText>
      <View style={styles.paginationActions}>
        <Button title="Anterior" variant="secondary" disabled={disabled || !hasPrevious} onPress={() => onPageChange(Math.max(0, pagination.offset - pagination.limit))} />
        <Button title="Próxima" variant="secondary" disabled={disabled || !hasNext} onPress={() => onPageChange(pagination.offset + pagination.limit)} />
      </View>
    </View>
  )
}

const styles = StyleSheet.create({
  flaps: { flexDirection: 'row', alignItems: 'center', gap: 3 },
  tile: { alignItems: 'center', justifyContent: 'center', overflow: 'hidden' },
  seam: { position: 'absolute', left: 0, right: 0, top: '50%', height: StyleSheet.hairlineWidth },
  card: { borderWidth: 1, borderRadius: radius.panel, padding: spacing.md, gap: 12 },
  button: { minHeight: 48, borderRadius: radius.control, borderWidth: 1, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 18 },
  field: { gap: 6 },
  fieldLabel: { fontSize: 13 },
  input: { borderWidth: 1, minHeight: 48, borderRadius: radius.control, paddingHorizontal: 12, fontSize: 16 },
  notice: { borderRadius: radius.panel, padding: 12 },
  loading: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 12 },
  title: { gap: 4 },
  row: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 12, paddingVertical: 10, borderBottomWidth: StyleSheet.hairlineWidth },
  switcher: { flexDirection: 'row', alignSelf: 'flex-start', borderWidth: 1, borderRadius: 999, padding: 2 },
  switcherOption: { minHeight: 36, paddingHorizontal: 14, borderRadius: 999, alignItems: 'center', justifyContent: 'center' },
  pagination: { alignItems: 'center', gap: 8, paddingTop: 8 },
  paginationActions: { flexDirection: 'row', gap: 8 },
})
