import { useRef, useState } from 'react'
import type { RowMenuItem } from './RowMenu'

/** The one open "⋯" menu. What was chosen runs once the menu has closed; closed without a choice, the row takes focus back. */
export function useRowMenu({ ignoreClicks }: { ignoreClicks: (ms: number) => void }) {
  const [menuFor, setMenuFor] = useState<string | null>(null)
  const afterMenu = useRef<RowMenuItem['run'] | null>(null)
  const onChoose = (run: RowMenuItem['run']) => {
    afterMenu.current = run
    // A touch on a menu item must not land on the row below once the menu is gone.
    ignoreClicks(500)
  }
  const onClosed = (restoreRow: () => void) => {
    const run = afterMenu.current
    afterMenu.current = null
    if (run) run(restoreRow)
    else restoreRow()
  }
  return { menuFor, setMenuFor, onChoose, onClosed }
}
