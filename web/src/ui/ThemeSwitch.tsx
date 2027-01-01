import { useLayoutEffect, useState } from 'react'
import { Segmented } from './Segmented'
import { OPTIONS } from './themeOptions'
import { usePersonalAppearance, useUpdateAppearance } from '../data/preferences'
import { useSession } from '../data/queries'
import { initTheme, useResolvedTheme, readThemeChoice, setThemeChoice, type ThemeChoice } from './theme'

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

const SEGMENTS = OPTIONS.map(({ value, label, Icon }) => ({ value, label, icon: <Icon /> }))

export function ThemeOptions({ choice, pick, className }: { choice: ThemeChoice; pick: (value: ThemeChoice) => void; className?: string }) {
  return <Segmented label="Theme" value={choice} segments={SEGMENTS} onChange={pick} glyphs className={className} />
}
