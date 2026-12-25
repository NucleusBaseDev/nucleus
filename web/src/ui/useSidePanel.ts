import { useCallback } from 'react'
import { useCommands } from './commands/registry'
import { usePanelShown } from './usePanelShown'

/**
 * A screen's side panel, shown or hidden, with its toggle command. The panel's own
 * element carries `data-side-panel`: hiding it moves focus out of it, to the
 * toggle.
 */
export function useSidePanel() {
  const [shown, setShown] = usePanelShown('side')
  const toggle = () => {
    if (shown && document.activeElement?.closest('[data-side-panel]')) {
      document.querySelector<HTMLButtonElement>('[data-testid="side-panel-toggle"]')?.focus()
    }
    setShown(!shown)
  }
  useCommands({ 'side.toggle': toggle })
  const show = useCallback(() => setShown(true), [setShown])
  return { shown, show, toggle }
}
