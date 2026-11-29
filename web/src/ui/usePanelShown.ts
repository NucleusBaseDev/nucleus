import { useState } from 'react'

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
 * Whether a panel is shown, remembered by this browser across screens and
 * reloads. Without storage it starts shown and still toggles.
 */
export function usePanelShown(panel: Panel): [boolean, (shown: boolean) => void] {
  const [shown, setShown] = useState(() => stored(panel))
  const set = (next: boolean) => {
    setShown(next)
    try {
      window.localStorage.setItem(keyOf(panel), next ? 'shown' : 'hidden')
    } catch {
      // Not remembered.
    }
  }
  return [shown, set]
}
