import { useEffect } from 'react'
import { tabRestoring } from '../data/epoch'

/** Autosave runs this long after the last edit (and at once on pagehide). */
export const AUTOSAVE_MS = 600

/**
 * Autosave's last chances: `save` runs when the tab is hidden or closing
 * (`keepalive`: the request may outlive the page) and, without it, when the
 * screen goes away. Pass a memoized `save`: when it changes, the previous one
 * is called with `false` before the new one takes over.
 */
export function useSaveOnLeave(save: (keepalive: boolean) => boolean | void) {
  useEffect(() => {
    const onHide = () => { if (!tabRestoring()) save(true) }
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      // A browser can stop asynchronous writes as soon as it closes the tab.
      // Warn only when an outstanding edit could not be backed up.
      if (!tabRestoring() && save(true) === false) {
        event.preventDefault()
        event.returnValue = true
      }
    }
    const onVisibility = () => {
      if (document.visibilityState === 'hidden') onHide()
    }
    window.addEventListener('pagehide', onHide)
    window.addEventListener('beforeunload', onBeforeUnload)
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      window.removeEventListener('pagehide', onHide)
      window.removeEventListener('beforeunload', onBeforeUnload)
      document.removeEventListener('visibilitychange', onVisibility)
      if (!tabRestoring()) save(false)
    }
  }, [save])
}
