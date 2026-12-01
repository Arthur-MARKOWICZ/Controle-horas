import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import ImportPage from './ImportPage'

const downloadTemplateMock = vi.fn()
const importFileMock = vi.fn()
const useMigrationMock = vi.fn()

vi.mock('../../layouts/MainLayout', () => ({ default: ({ children }: { children: ReactNode }) => children }))
vi.mock('../../hooks/useMigration', () => ({ useMigration: () => useMigrationMock() }))

const baseState = {
  isDownloading: false,
  isImporting: false,
  error: '',
  message: '',
  importResult: null,
  downloadTemplate: downloadTemplateMock,
  importFile: importFileMock,
}

describe('ImportPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    importFileMock.mockResolvedValue(true)
    useMigrationMock.mockReturnValue(baseState)
  })

  it('imports only after a file is chosen and the import button is pressed', async () => {
    const user = userEvent.setup()
    render(<ImportPage />)

    expect(screen.getByRole('heading', { level: 1, name: 'Importação' })).toBeInTheDocument()
    expect(screen.getByText('Planilha CSV ou XLSX, até 2 MB e 5.000 linhas.')).toBeInTheDocument()
    const importButton = screen.getByRole('button', { name: 'Importar' })
    expect(importButton).toBeDisabled()

    const file = new File(['email,date\n'], 'registros.csv', { type: 'text/csv' })
    await user.upload(screen.getByLabelText('Arquivo de importação'), file)
    expect(screen.getByText('registros.csv')).toBeInTheDocument()
    expect(importFileMock).not.toHaveBeenCalled()

    await user.click(importButton)
    await waitFor(() => expect(importFileMock).toHaveBeenCalledWith(file))
    expect(await screen.findByText('Nenhum arquivo selecionado.')).toBeInTheDocument()
  })

  it('downloads the templates in both formats', async () => {
    const user = userEvent.setup()
    render(<ImportPage />)

    await user.click(screen.getByRole('button', { name: 'Baixar modelo CSV' }))
    await user.click(screen.getByRole('button', { name: 'Baixar modelo XLSX' }))

    expect(downloadTemplateMock).toHaveBeenNthCalledWith(1, 'csv')
    expect(downloadTemplateMock).toHaveBeenNthCalledWith(2, 'xlsx')
  })

  it('shows the import summary and the row errors', () => {
    useMigrationMock.mockReturnValue({
      ...baseState,
      message: 'Importação concluída.',
      importResult: { importedCount: 12, errorCount: 1, errors: [{ row: 4, message: 'Invalid date' }] },
    })
    render(<ImportPage />)

    expect(screen.getByRole('status')).toHaveTextContent('Importação concluída.')
    expect(screen.getByRole('columnheader', { name: 'Linhas importadas' })).toBeInTheDocument()
    expect(screen.getByText('12')).toBeInTheDocument()
    expect(screen.getByRole('table', { name: 'Erros por linha' })).toBeInTheDocument()
    expect(screen.getByText('Invalid date')).toBeInTheDocument()
  })

  it('shows the request error as an alert', () => {
    useMigrationMock.mockReturnValue({ ...baseState, error: 'Arquivo maior que 2 MB.' })
    render(<ImportPage />)

    expect(screen.getByRole('alert')).toHaveTextContent('Arquivo maior que 2 MB.')
  })
})
