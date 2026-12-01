import { useRef, useState } from 'react'
import type { ChangeEvent } from 'react'
import MainLayout from '../../layouts/MainLayout'
import { useMigration } from '../../hooks/useMigration'
import ui from '../../styles/ui.module.css'
import styles from './ImportPage.module.css'

function ImportPage() {
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const {
    isDownloading,
    isImporting,
    error,
    message,
    importResult,
    downloadTemplate,
    importFile,
  } = useMigration()

  const onFileChange = (event: ChangeEvent<HTMLInputElement>) => {
    setSelectedFile(event.target.files?.[0] ?? null)
  }

  const onImport = async () => {
    if (!selectedFile) {
      return
    }
    const imported = await importFile(selectedFile)
    if (imported) {
      setSelectedFile(null)
      if (fileInputRef.current) {
        fileInputRef.current.value = ''
      }
    }
  }

  return (
    <MainLayout>
      <main className={ui.page}>
        <header className={ui.pageHeader}>
          <div>
            <h1 className={ui.pageTitle}>Importação</h1>
            <p className={ui.pageSubtitle}>Planilha CSV ou XLSX, até 2 MB e 5.000 linhas.</p>
          </div>
        </header>

        <div className={ui.stack}>
          <section className={ui.panel} aria-labelledby="upload-title">
            <div className={ui.panelHeader}>
              <div>
                <h2 id="upload-title" className={ui.panelTitle}>Enviar arquivo</h2>
                <p className={ui.panelSubtitle}>Registros vindos de outro sistema, no formato do modelo abaixo.</p>
              </div>
            </div>

            <div className={styles.dropArea}>
              <label className={`${ui.button} ${styles.fileButton}`}>
                Escolher arquivo
                <input
                  ref={fileInputRef}
                  className={styles.fileInput}
                  type="file"
                  accept=".csv,.xlsx"
                  aria-label="Arquivo de importação"
                  disabled={isImporting}
                  onChange={onFileChange}
                />
              </label>
              <span className={selectedFile ? styles.fileName : ui.muted}>
                {selectedFile ? selectedFile.name : 'Nenhum arquivo selecionado.'}
              </span>
            </div>

            <div className={`${ui.formActions} ${styles.importActions}`}>
              <button
                type="button"
                className={`${ui.buttonPrimary} ${styles.importButton}`}
                disabled={!selectedFile || isImporting}
                onClick={onImport}
              >
                {isImporting ? 'Importando…' : 'Importar'}
              </button>
              {(error || message) && (
                <p className={error ? ui.error : ui.success} role={error ? 'alert' : 'status'}>
                  {error || message}
                </p>
              )}
            </div>
          </section>

          <section className={ui.panel} aria-labelledby="template-title">
            <div className={ui.panelHeader}>
              <div>
                <h2 id="template-title" className={ui.panelTitle}>Arquivo modelo</h2>
                <p className={ui.panelSubtitle}>
                  Colunas: email, date, entry_at, exit_at, close_reason (PAUSE, LUNCH ou EXIT). Use DD/MM/YYYY para a
                  data, como 14/07/2026, e HH:mm em 24 horas para os horários, como 13:00; os horários são de São Paulo.
                </p>
              </div>
            </div>
            <div className={ui.formActions}>
              <button type="button" className={ui.button} disabled={isDownloading} onClick={() => downloadTemplate('csv')}>
                Baixar modelo CSV
              </button>
              <button type="button" className={ui.button} disabled={isDownloading} onClick={() => downloadTemplate('xlsx')}>
                Baixar modelo XLSX
              </button>
            </div>
          </section>

          {importResult && (
            <section className={ui.panel} aria-labelledby="result-title">
              <div className={ui.panelHeader}>
                <h2 id="result-title" className={ui.panelTitle}>Resultado</h2>
              </div>
              <div className={ui.tableWrap}>
                <table className={ui.table}>
                  <thead>
                    <tr>
                      <th scope="col">Linhas importadas</th>
                      <th scope="col">Linhas com erro</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr>
                      <td className={styles.count}>{importResult.importedCount}</td>
                      <td className={importResult.errorCount > 0 ? `${styles.count} ${ui.late}` : styles.count}>
                        {importResult.errorCount}
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>

              {importResult.errors?.length > 0 && (
                <div className={`${ui.tableWrap} ${styles.errorTable}`}>
                  <table className={ui.table}>
                    <caption className={styles.caption}>Erros por linha</caption>
                    <thead>
                      <tr>
                        <th scope="col">Linha</th>
                        <th scope="col">Mensagem</th>
                      </tr>
                    </thead>
                    <tbody>
                      {importResult.errors.map((item) => (
                        <tr key={`${item.row}-${item.message}`}>
                          <td className={styles.count}>{item.row}</td>
                          <td className={ui.late}>{item.message}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          )}
        </div>
      </main>
    </MainLayout>
  )
}

export default ImportPage
