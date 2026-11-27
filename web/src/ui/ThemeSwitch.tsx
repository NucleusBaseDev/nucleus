import { useState, type KeyboardEvent } from 'react'
import { MonitorIcon, MoonIcon, SunIcon } from './icons'
import { readThemeChoice, setThemeChoice, type ThemeChoice } from './theme'

const OPTIONS: { value: ThemeChoice; label: string; Icon: typeof SunIcon }[] = [
  { value: 'light', label: 'Light', Icon: SunIcon },
  { value: 'dark', label: 'Dark', Icon: MoonIcon },
  { value: 'system', label: 'System', Icon: MonitorIcon },
]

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
    <div className={className ? `theme-switch ${className}` : 'theme-switch'} role="radiogroup" aria-label="Theme" onKeyDown={onKey}>
      {OPTIONS.map(({ value, label, Icon }) => (
        <button
          key={value}
          type="button"
          role="radio"
          aria-checked={choice === value}
          aria-label={label}
          tabIndex={choice === value ? 0 : -1}
          data-value={value}
          className="theme-switch-option"
          onClick={() => pick(value)}
        >
          <Icon />
        </button>
      ))}
    </div>
  )
}
