import { useContext, useEffect } from 'react'
import { KbContext } from '../data/kbContext'

const PRODUCT = 'Nucleus'

/**
 * Names the browser tab, and with it the entry in the browser's history, after
 * the open screen: what is open first, then the organization, or the product
 * outside one. The tab has the product's name again when the screen goes, so an
 * item's name never outlives it. Without a name (still loading, or a part of the
 * screen names the tab, such as NotFound) this one leaves the tab alone.
 */
export function useScreenTitle(name: string | undefined) {
  const place = useContext(KbContext)?.org.name ?? PRODUCT
  const title = name && `${name} · ${place}`
  useEffect(() => {
    if (!title) return
    document.title = title
    return () => {
      document.title = PRODUCT
    }
  }, [title])
}
