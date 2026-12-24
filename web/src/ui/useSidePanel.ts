import { useCallback } from 'react'
import { useCommands } from './commands/registry'
import { usePanelShown } from './usePanelShown'

/**
 * A screen's side panel, shown or hidden, with its toggle command. `panel` is
 * the selector of the panel's own element: hiding it moves focus out of it, to
 * the toggle.
 */
export function useSidePanel(panel: string) {
  const [shown, setShown] = usePanelShown('side')
  const toggle = () => {
    if (shown && document.activeElement?.closest(panel)) {
      document.querySelector<HTMLButtonElement>('[data-testid="side-panel-toggle"]')?.focus()
    }
    setShown(!shown)
  }
  useCommands({ 'side.toggle': toggle })
  const show = useCallback(() => setShown(true), [setShown])
  return { shown, show, toggle }
}
