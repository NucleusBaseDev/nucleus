import { expect, it } from 'vitest'
import { stylesheetSingleton } from './cspStyleSingleton'

// jsdom has no constructable stylesheets: stand in for them.
class FakeSheet {
  css = ''
  replaceSync(css: string) {
    this.css = css
  }
}

it('adopts the sheet on the first add and removes it on the last remove', () => {
  const g = globalThis as unknown as { CSSStyleSheet: unknown }
  const real = g.CSSStyleSheet
  g.CSSStyleSheet = FakeSheet
  const doc = document as unknown as { adoptedStyleSheets: unknown[] }
  // An own, plain property, whatever jsdom defines on the prototype.
  Object.defineProperty(document, 'adoptedStyleSheets', { value: [], writable: true, configurable: true })
  try {
    const s = stylesheetSingleton()
    s.add('body { overflow: hidden }')
    s.add('body { overflow: hidden }')
    expect(doc.adoptedStyleSheets).toHaveLength(1)
    expect((doc.adoptedStyleSheets[0] as FakeSheet).css).toBe('body { overflow: hidden }')
    s.remove()
    expect(doc.adoptedStyleSheets).toHaveLength(1)
    s.remove()
    expect(doc.adoptedStyleSheets).toHaveLength(0)
  } finally {
    g.CSSStyleSheet = real
    delete (doc as { adoptedStyleSheets?: unknown[] }).adoptedStyleSheets
  }
})
