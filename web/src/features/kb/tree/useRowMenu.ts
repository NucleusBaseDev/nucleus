import { useRef, useState } from 'react'

/** The one open "⋯" menu. What was chosen runs once the menu has closed; closed without a choice, the row takes focus back. */
export function useRowMenu({ ignoreClicks, focusRow }: { ignoreClicks: (ms: number) => void; focusRow: (id: string) => void }) {
  const [menuFor, setMenuFor] = useState<string | null>(null)
  const afterMenu = useRef<(() => void) | null>(null)
  const onChoose = (run: () => void) => {
    afterMenu.current = run
    // A touch on a menu item must not land on the row below once the menu is gone.
    ignoreClicks(500)
  }
  const onClosed = (id: string) => {
    const run = afterMenu.current
    afterMenu.current = null
    if (run) run()
    else focusRow(id)
  }
  return { menuFor, setMenuFor, onChoose, onClosed }
}
