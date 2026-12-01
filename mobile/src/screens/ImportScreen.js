import { useState } from 'react'
import * as DocumentPicker from 'expo-document-picker'
import { StyleSheet, View } from 'react-native'
import { AppText, Button, Card, Notice, Row, TimeText, Title } from '../components/Ui'
import { Screen } from '../components/Screen'
import { downloadAndShare } from '../services/fileService'
import { importWorkLogs } from '../services/migrationService'
import { errorMessage } from '../utils/errorMessage'
import { useTheme } from '../contexts/ThemeContext'
import { radius, spacing } from '../styles/theme'

export default function ImportScreen() {
  const { theme } = useTheme()
  const [file, setFile] = useState(null)
  const [result, setResult] = useState(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const select = async () => {
    const selection = await DocumentPicker.getDocumentAsync({ type: ['text/csv', 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'], copyToCacheDirectory: true })
    if (!selection.canceled) setFile(selection.assets[0])
  }
  const download = async (format) => {
    try { setLoading(true); setError(''); await downloadAndShare(`/api/migrations/template.${format}`, `work-logs-template.${format}`) } catch (err) { setError(errorMessage(err)) } finally { setLoading(false) }
  }
  const upload = async () => {
    if (!file) return setError('Selecione um arquivo CSV ou XLSX.')
    try { setLoading(true); setError(''); const response = await importWorkLogs(file); setResult(response.data) } catch (err) { setError(errorMessage(err)) } finally { setLoading(false) }
  }

  return (
    <Screen>
      <Title subtitle="Planilha CSV ou XLSX, até 2 MB e 5.000 linhas.">Importação</Title>
      <Card>
        <AppText variant="section">Enviar arquivo</AppText>
        <View style={[styles.dropArea, { borderColor: theme.lineStrong }]}>
          <Button variant="secondary" title="Escolher arquivo" disabled={loading} onPress={select} />
          <AppText variant={file ? 'strong' : 'body'} tone={file ? 'ink' : 'muted'}>{file?.name || 'Nenhum arquivo selecionado.'}</AppText>
        </View>
        <Button title={loading ? 'Importando…' : 'Importar'} disabled={loading || !file} onPress={upload} />
      </Card>
      <Card>
        <AppText variant="section">Arquivo modelo</AppText>
        <AppText tone="muted" variant="small">Colunas: email, date, entry_at, exit_at, close_reason (PAUSE, LUNCH ou EXIT). Use data DD/MM/YYYY e horários HH:mm em 24 horas, como <TimeText size={13} waiting>13:00</TimeText>.</AppText>
        <Button variant="secondary" title="Baixar modelo CSV" disabled={loading} onPress={() => download('csv')} />
        <Button variant="secondary" title="Baixar modelo XLSX" disabled={loading} onPress={() => download('xlsx')} />
      </Card>
      <Notice message={error} />
      {result && (
        <Card>
          <AppText variant="section">Resultado</AppText>
          <View>
            <Row><AppText>Linhas importadas</AppText><AppText variant="strong">{result.importedCount}</AppText></Row>
            <Row><AppText>Linhas com erro</AppText><AppText variant="strong" tone={result.errorCount > 0 ? 'late' : 'ink'}>{result.errorCount}</AppText></Row>
            {result.errors?.map((item) => (
              <Row key={`${item.row}-${item.message}`} style={styles.errorRow}>
                <AppText variant="small" tone="muted">Linha {item.row}</AppText>
                <AppText variant="small" tone="late" style={styles.errorMessage}>{item.message}</AppText>
              </Row>
            ))}
          </View>
        </Card>
      )}
    </Screen>
  )
}

// Área de soltar arquivo: única borda tracejada permitida no sistema.
const styles = StyleSheet.create({
  dropArea: { borderWidth: 1, borderStyle: 'dashed', borderRadius: radius.panel, padding: spacing.md, gap: spacing.sm },
  errorRow: { alignItems: 'flex-start' },
  errorMessage: { flex: 1, textAlign: 'right' },
})
