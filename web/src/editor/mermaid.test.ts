import { describe, expect, it } from 'vitest'
import { isMermaid, MAX_MERMAID_ERROR, mermaidDocument, mermaidReport, mermaidScriptURL, mermaidTheme, scriptJSON } from './mermaid'

describe('isMermaid', () => {
  it('matches the mermaid language, case ignored', () => {
    expect(isMermaid('mermaid')).toBe(true)
    expect(isMermaid('Mermaid')).toBe(true)
    expect(isMermaid('mermaidx')).toBe(false)
    expect(isMermaid('')).toBe(false)
    expect(isMermaid(null)).toBe(false)
  })
})

describe('mermaidReport', () => {
  it('accepts only the three well-formed reports', () => {
    expect(mermaidReport({ type: 'nucleus-mermaid', ok: true })).toEqual({ ok: true })
    expect(mermaidReport({ type: 'nucleus-mermaid', unavailable: true })).toEqual({ unavailable: true })
    expect(mermaidReport({ type: 'nucleus-mermaid', error: 'Parse error' })).toEqual({ error: 'Parse error' })
    expect(mermaidReport({ type: 'nucleus-mermaid', error: 'x'.repeat(5000) })).toEqual({ error: 'x'.repeat(MAX_MERMAID_ERROR) })
    expect(mermaidReport({ type: 'nucleus-mermaid', ok: 'yes' })).toBeNull()
    expect(mermaidReport({ type: 'nucleus-mermaid', error: { html: '<b>' } })).toBeNull()
    expect(mermaidReport({ type: 'other', ok: true })).toBeNull()
    expect(mermaidReport('nucleus-html-preview-ready')).toBeNull()
    expect(mermaidReport(null)).toBeNull()
  })
})

describe('mermaidDocument', () => {
  const source = 'flowchart TD\n  A["</script><script>window.__pwned=1</script>"] --> B\n  %% & \u2028 <!-- -->'
  const html = mermaidDocument(source, { scriptURL: 'http://127.0.0.1:7070/assets/mermaid.min-abc.js' })

  it('keeps the source inside its script element', () => {
    expect(html.match(/<\/script>/g)).toHaveLength(1)
    expect(html).not.toContain('<script><script>')
    expect(html).not.toContain('<!--')
    const doc = new DOMParser().parseFromString(html, 'text/html')
    const scripts = doc.querySelectorAll('script')
    expect(scripts).toHaveLength(1)
    const m = /var p = (\{.*\});\n/.exec(scripts[0].textContent ?? '')
    expect(m).not.toBeNull()
    const payload = JSON.parse(m![1]) as { source: string; script: string; config: Record<string, unknown> }
    expect(payload.source).toBe(source)
    expect(payload.script).toBe('http://127.0.0.1:7070/assets/mermaid.min-abc.js')
    expect(payload.config).toMatchObject({ startOnLoad: false, securityLevel: 'strict', theme: 'base' })
  })

  it('reports back to the parent', () => {
    expect(html).toContain("m.type = 'nucleus-mermaid'")
    expect(html).toContain('post({ ok: true })')
    expect(html).toContain('post({ unavailable: true })')
  })

  it('passes the theme on', () => {
    const themed = mermaidDocument('graph LR', { scriptURL: 'x', theme: { dark: true, fontFamily: 'system-ui', variables: { primaryColor: '#18191c' } } })
    expect(themed).toContain('"themeVariables":{"primaryColor":"#18191c","darkMode":true,"fontFamily":"system-ui"}')
  })
})

describe('scriptJSON', () => {
  it('escapes markup characters', () => {
    expect(scriptJSON({ a: '</script>&\u2028' })).toBe('{"a":"\\u003c/script\\u003e\\u0026\\u2028"}')
  })
})

describe('mermaidTheme', () => {
  it('reads plain hex tokens at the element', () => {
    const root = document.createElement('div')
    root.setAttribute('data-theme', 'dark')
    const el = document.createElement('div')
    root.append(el)
    document.body.append(root)
    el.style.setProperty('--card', '#18191C')
    el.style.setProperty('--ink', 'rgb(1, 2, 3)')
    const t = mermaidTheme(el)
    expect(t.dark).toBe(true)
    expect(t.variables.primaryColor).toBe('#18191C')
    expect(t.variables.primaryTextColor).toBeUndefined()
    root.remove()
  })
})

describe('mermaidScriptURL', () => {
  it('is an absolute URL of the bundled script', () => {
    expect(mermaidScriptURL('http://127.0.0.1:7070/o/x')).toMatch(/^http:\/\/127\.0\.0\.1:7070\/.*mermaid\.min.*\.js/)
  })
})
