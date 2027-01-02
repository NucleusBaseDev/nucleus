import { useCallback } from 'react'
import { useCommands } from './commands/registry'
import { useIsPhone } from './useIsPhone'
import { usePanelShown } from './usePanelShown'

/**
 * A screen's side panel, shown or hidden, with its toggle command. The panel's own
 * element carries `data-side-panel`: hiding it moves focus out of it, to the
 * toggle. On a tablet it is `over` the content and hidden at first
 * (usePanelShown), and ui/ItemLayout.tsx takes care of the focus. The phone has
 * no panel and nothing to hide: what it holds is in the text and the "⋯" menu there.
 * `item` is the open issue or page.
 */
export function useSidePanel(item: string) {
  const phone = useIsPhone()
  const [shown, setShown, over] = usePanelShown('side', item)
  const toggle = () => {
    if (shown && !over && document.activeElement?.closest('[data-side-panel]')) {
      document.querySelector<HTMLButtonElement>('[data-testid="side-panel-toggle"]')?.focus()
    }
    setShown(!shown)
  }
  useCommands({ 'side.toggle': !phone && toggle })
  const show = useCallback(() => {
    if (!phone) setShown(true)
  }, [phone, setShown])
  return { shown: phone || shown, show, toggle, over: !phone && over, close: () => setShown(false) }
}
