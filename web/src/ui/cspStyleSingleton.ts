import { useEffect, useRef, type FC } from 'react'

/**
 * Drop-in for `react-style-singleton` (aliased in vite.config.ts), which
 * Radix's scroll lock (react-remove-scroll-bar) uses to add a <style> tag
 * while a dialog or menu is open. The CSP (AD-33) refuses inline <style>
 * tags, so this adopts a constructed stylesheet instead: the CSS still comes
 * only from the app's own bundle. Same API and reference counting.
 */
export function stylesheetSingleton() {
  let counter = 0
  let sheet: CSSStyleSheet | null = null
  return {
    add(style: string) {
      if (counter === 0 && typeof document !== 'undefined' && 'adoptedStyleSheets' in document) {
        try {
          sheet = new CSSStyleSheet()
          sheet.replaceSync(style)
          document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet]
        } catch {
          sheet = null
        }
      }
      counter++
    },
    remove() {
      counter--
      if (counter === 0 && sheet) {
        const s = sheet
        document.adoptedStyleSheets = document.adoptedStyleSheets.filter((x) => x !== s)
        sheet = null
      }
    },
  }
}

export function styleHookSingleton() {
  const sheet = stylesheetSingleton()
  return (styles: string, isDynamic?: boolean) => {
    // As upstream: re-applied on change only when dynamic.
    const key = isDynamic ? styles : ''
    const initial = useRef(styles)
    useEffect(() => {
      sheet.add(key || initial.current)
      return () => sheet.remove()
    }, [key])
  }
}

export function styleSingleton(): FC<{ styles: string; dynamic?: boolean }> {
  const useStyle = styleHookSingleton()
  return function Sheet({ styles, dynamic }) {
    useStyle(styles, dynamic)
    return null
  }
}
