import { useLayoutEffect, useState, type KeyboardEvent } from 'react'
import { classes } from './classes'
import { OPTIONS } from './themeOptions'
import { usePersonalAppearance, useUpdateAppearance } from '../data/preferences'
import { useSession } from '../data/queries'
import { initTheme, useResolvedTheme, readThemeChoice, setThemeChoice, type ThemeChoice } from './theme'
import styles from './ThemeSwitch.module.css'

function storedChoice(): ThemeChoice {
  try {
    return readThemeChoice(window.localStorage)
  } catch {
    return 'system'
  }
}

/**
 * The login and wizard Light / Dark / System switch: a radio group "Theme"
 * drawn as a three-segment icon control (EXPERIENCE Accessible names).
 * Arrow keys move the choice; one tab stop.
 */
export function ThemeSwitch({ className }: { className?: string }) {
  const [choice, setChoice] = useState<ThemeChoice>(storedChoice)
  const pick = (v: ThemeChoice) => {
    setChoice(v)
    setThemeChoice(v)
  }
  useLayoutEffect(() => initTheme(), [])
  return <ThemeOptions className={className} choice={choice} pick={pick} />
}

export function AppearanceBinding({ preview }: { preview?: ThemeChoice }) {
  const choice = usePersonalAppearance()
  const theme = useResolvedTheme(preview ?? choice)
  useLayoutEffect(() => {
    document.documentElement.dataset.theme = theme
  }, [theme])
  return null
}

export function AccountSwitch({ className }: { className?: string }) {
  const choice = usePersonalAppearance()
  const update = useUpdateAppearance(useSession().data?.user?.id)
  return <ThemeOptions className={className} choice={choice} pick={(appearance) => update.mutate({ appearance })} />
}

export function ThemeOptions({ choice, pick, className }: { choice: ThemeChoice; pick: (value: ThemeChoice) => void; className?: string }) {
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const i = OPTIONS.findIndex((o) => o.value === choice)
    const step = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0
    if (!step) return
    e.preventDefault()
    const next = OPTIONS[(i + step + OPTIONS.length) % OPTIONS.length]
    pick(next.value)
    e.currentTarget.querySelector<HTMLButtonElement>(`[data-value="${next.value}"]`)?.focus()
  }
  return (
    <div className={classes(styles.themeSwitch, className)} role="radiogroup" aria-label="Theme" onKeyDown={onKey}>
      {OPTIONS.map(({ value, label, Icon }) => (
        <button
          key={value}
          type="button"
          role="radio"
          aria-checked={choice === value}
          aria-label={label}
          tabIndex={choice === value ? 0 : -1}
          data-value={value}
          className={styles.themeOption}
          onClick={() => pick(value)}
        >
          <Icon />
        </button>
      ))}
    </div>
  )
}
