import { useState } from 'react'
import { useIsTablet } from './useIsTablet'

export type Panel = 'navigation' | 'side'

const keyOf = (panel: Panel) => `nucleus.panel.${panel}`

function stored(panel: Panel): boolean {
  try {
    return window.localStorage.getItem(keyOf(panel)) !== 'hidden'
  } catch {
    return true
  }
}

/**
 * Whether a panel is shown. On a wide screen this browser remembers it across
 * screens and reloads; without storage it starts shown and still toggles. On a
 * tablet the panel is `over` the content: it starts hidden, on every load and
 * whenever the window gets that wide or that narrow, and what is chosen there is
 * never stored, so the wide screen's choice comes back with its width.
 * `place`: what is open; a panel over the content is hidden once that is
 * something else.
 */
export function usePanelShown(panel: Panel, place: string): [shown: boolean, setShown: (shown: boolean) => void, over: boolean] {
  const over = useIsTablet()
  const [shown, setShown] = useState(() => stored(panel))
  const [openOn, setOpenOn] = useState<string | null>(null)
  const [wasOver, setWasOver] = useState(over)
  if (wasOver !== over) {
    setWasOver(over)
    setOpenOn(null)
  } else if (openOn !== null && openOn !== place) {
    // Also for good, so that going back doesn't open it again.
    setOpenOn(null)
  }
  const set = (next: boolean) => {
    if (over) return setOpenOn(next ? place : null)
    setShown(next)
    try {
      window.localStorage.setItem(keyOf(panel), next ? 'shown' : 'hidden')
    } catch {
      // Not remembered.
    }
  }
  return [over ? openOn === place : shown, set, over]
}
