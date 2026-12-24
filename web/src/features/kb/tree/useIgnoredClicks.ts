import { useCallback, useRef } from 'react'

/** Clicks that only end something else (a drag, a touch on a menu item) and must open no row. */
export function useIgnoredClicks() {
  const ignoring = useRef(false)
  const ignoreClicks = useCallback((ms: number) => {
    ignoring.current = true
    setTimeout(() => (ignoring.current = false), ms)
  }, [])
  const clicksIgnored = () => ignoring.current
  return { ignoreClicks, clicksIgnored }
}
