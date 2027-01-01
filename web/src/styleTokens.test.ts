// @vitest-environment node
import stylelint from 'stylelint'
import { expect, it } from 'vitest'

// The lint rules for text size, weight and corners: only the tokens of DESIGN.md pass,
// and a file's own tokens (the sign-in screen, the watermark) only in that file.

const ANY = 'src/ui/field.module.css'
const LOGIN = 'src/features/auth/Login.module.css'
const TODAY = 'src/features/today/TodayScreen.module.css'
const PROSE = 'src/editor/prose.css'

async function refused(declaration: string, codeFilename: string) {
  const { results } = await stylelint.lint({ code: `.a {\n  ${declaration};\n}\n`, codeFilename, configFile: 'stylelint.config.js' })
  return results[0].warnings.length > 0
}

it.each([
  ['font-weight: 650', ANY],
  ['font-weight: bold', ANY],
  ['font-weight: var(--weight-login-headline)', ANY],
  ['border-radius: 9px', ANY],
  ['border-radius: 50%', ANY],
  ['border-radius: var(--round-panel) 26px 0 0', ANY],
  ['border-top-left-radius: 4px', ANY],
  ['border-radius: var(--round-login)', ANY],
  ['font-size: 13px', ANY],
  ['font-size: 1.2em', ANY],
  ['font-size: var(--type-size-13)', ANY],
  ['font-size: var(--space-13)', ANY],
  ['font-size: var(--text-login-large)', ANY],
  ['font-size: calc(var(--text-heading) * 1.25)', ANY],
  ['font: 600 var(--text-tag) var(--font-ui)', ANY],
  ['--round-control: 3px', ANY],
  ['&:hover { color: red }', ANY],
  ['font-size: var(--text-watermark-fit)', LOGIN],
  ['font-size: var(--text-login-large)', TODAY],
])('refuses %s in %s', async (declaration, file) => {
  expect(await refused(declaration, file)).toBe(true)
})

it.each([
  ['font-size: var(--text-meta)', ANY],
  ['font-weight: var(--weight-strong)', ANY],
  ['border-radius: var(--round-panel) var(--round-panel) 0 0', ANY],
  ['border-radius: calc(var(--round-control) - var(--space-3))', ANY],
  ['border-radius: inherit', ANY],
  ['font: inherit', ANY],
  ['font-size: var(--text-login-large)', LOGIN],
  ['border-radius: var(--round-login)', LOGIN],
  ['font-size: var(--text-watermark-fit)', TODAY],
  ['font-size: calc(var(--text-heading) * 1.25)', PROSE],
])('allows %s in %s', async (declaration, file) => {
  expect(await refused(declaration, file)).toBe(false)
})

it('sets no size, weight or corner in a style attribute', () => {
  const code = import.meta.glob(['./**/*.tsx', '!./**/*.test.tsx', '!./**/*.stories.tsx'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>
  const raw = /\b(fontSize|fontWeight|borderRadius)\s*:/
  expect(raw.test('<p style={{ fontSize: 13 }} />')).toBe(true)
  expect(Object.keys(code).filter((file) => raw.test(code[file]))).toEqual([])
})
