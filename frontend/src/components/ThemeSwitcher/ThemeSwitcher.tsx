import { THEMES, THEME_LABELS } from '../../contexts/theme'
import { useTheme } from '../../hooks/useTheme'
import styles from './ThemeSwitcher.module.css'

function ThemeSwitcher() {
  const { theme, setTheme } = useTheme()
  return (
    <div className={styles.switcher} role="radiogroup" aria-label="Tema">
      {THEMES.map((option) => (
        <button
          key={option}
          type="button"
          role="radio"
          aria-checked={theme === option}
          className={theme === option ? `${styles.option} ${styles.active}` : styles.option}
          onClick={() => setTheme(option)}
        >
          {THEME_LABELS[option]}
        </button>
      ))}
    </div>
  )
}

export default ThemeSwitcher
