import styles from './FlapNumber.module.css'

export type FlapTone = 'neutral' | 'negative' | 'positive'

interface FlapNumberProps {
  /** Valor já formatado pelos utilitários de utils/formatTime (ex.: "17:23", "-2h51"). */
  value: string
  tone?: FlapTone
  size?: 'md' | 'lg'
}

const DIGIT = /\d/
const MINUS = /^[-−]$/

/**
 * Plaqueta de virar (DESIGN.md › Components › Plaqueta). Cada dígito é uma
 * plaqueta; separadores (":", "h", "+", "−") ficam soltos. O texto completo
 * fica disponível para leitores de tela e buscas; as células são decorativas.
 */
function FlapNumber({ value, tone = 'neutral', size = 'md' }: FlapNumberProps) {
  const characters = [...value]
  return (
    <span className={`${styles.flaps} ${styles[tone]} ${size === 'lg' ? styles.lg : ''}`}>
      <span className={styles.srOnly}>{value}</span>
      <span className={styles.cells} aria-hidden="true">
        {characters.map((character, index) => {
          const isDigit = DIGIT.test(character)
          const display = MINUS.test(character) ? '−' : character
          return (
            <span
              // A chave inclui o caractere: quando o dígito muda, a plaqueta é remontada e vira.
              key={`${index}-${character}`}
              className={isDigit ? styles.tile : styles.separator}
            >
              {display}
            </span>
          )
        })}
      </span>
    </span>
  )
}

export default FlapNumber
