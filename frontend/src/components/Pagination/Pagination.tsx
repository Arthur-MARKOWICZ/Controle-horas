import ui from '../../styles/ui.module.css'
import styles from './Pagination.module.css'

interface PaginationData { limit: number; offset: number; total: number }

interface PaginationProps {
  pagination?: PaginationData
  onPageChange: (offset: number) => void
  disabled?: boolean
}

function Pagination({ pagination, onPageChange, disabled = false }: PaginationProps) {
  if (!pagination || pagination.total <= pagination.limit) return null

  const first = pagination.offset + 1
  const last = Math.min(pagination.offset + pagination.limit, pagination.total)
  const hasPrevious = pagination.offset > 0
  const hasNext = pagination.offset + pagination.limit < pagination.total

  return (
    <nav className={styles.pagination} aria-label="Paginação">
      <span className={ui.muted}>{first}–{last} de {pagination.total}</span>
      <div className={styles.actions}>
        <button className={ui.button} type="button" disabled={disabled || !hasPrevious} onClick={() => onPageChange(Math.max(0, pagination.offset - pagination.limit))}>Anterior</button>
        <button className={ui.button} type="button" disabled={disabled || !hasNext} onClick={() => onPageChange(pagination.offset + pagination.limit)}>Próxima</button>
      </div>
    </nav>
  )
}

export default Pagination
