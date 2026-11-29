import { useEffect } from 'react'

/**
 * Autosave's last chances: `save` runs when the tab is hidden or closing
 * (`keepalive`: the request may outlive the page) and, without it, when the
 * screen goes away. Pass a memoized `save`: when it changes, the previous one
 * is called with `false` before the new one takes over.
 */
export function useSaveOnLeave(save: (keepalive: boolean) => void) {
  useEffect(() => {
    const onHide = () => save(true)
    const onVisibility = () => {
      if (document.visibilityState === 'hidden') save(true)
    }
    window.addEventListener('pagehide', onHide)
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      window.removeEventListener('pagehide', onHide)
      document.removeEventListener('visibilitychange', onVisibility)
      save(false)
    }
  }, [save])
}
