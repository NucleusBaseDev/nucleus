import { useCallback } from 'react'
import { useCommands } from '../../../ui/commands/registry'
import { usePanelShown } from '../../../ui/usePanelShown'

/** The side panel, shown or hidden, with its toggle command. Hiding it moves focus out of it, to the toggle. */
export function useSidePanel() {
  const [shown, setShown] = usePanelShown('side')
  const toggle = () => {
    if (shown && document.activeElement?.closest('.issue-side-wrap, .issue-phone-side')) {
      document.querySelector<HTMLButtonElement>('[data-testid="side-panel-toggle"]')?.focus()
    }
    setShown(!shown)
  }
  useCommands({ 'side.toggle': toggle })
  const show = useCallback(() => setShown(true), [setShown])
  return { shown, show, toggle }
}
