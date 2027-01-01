// @vitest-environment node
import { expect, it } from 'vitest'

// Monospace means "this is a key or code" (DESIGN.md, Typography): issue keys,
// project prefixes, key caps, code, access tokens and version numbers. A file
// that sets the font, or draws an element that has it (code, kbd, pre, samp), is
// listed here with what it shows. Everything else uses the normal font, with
// tabular-nums where numbers stand in a column.

/** Style sheets that set the monospace font. An entry no longer needed fails too. */
const SHEETS: Record<string, string> = {
  './editor/SlashMenu.module.css': 'the characters to type for a block, such as ##',
  './editor/nodes/codeFrame.module.css': 'code',
  './editor/prose.css': 'inline code',
  './features/activity/ActivityFeed.module.css': 'issue keys',
  './features/auth/Field.module.css': 'the setup token',
  './features/history/versionText.module.css': 'version numbers',
  './features/issues/RowNesting.module.css': "the parent's key",
  './features/issues/board/CardContent.module.css': "the parent's key",
  './features/issues/issue/Attributes.module.css': "the parent's key",
  './features/issues/issue/IssueView.module.css': "the issue's key in the header",
  './features/issues/relatedIssues.module.css': 'issue keys',
  './features/palette/Palette.module.css': 'issue keys',
  './features/settings/LevelPicker.module.css': 'project prefixes',
  './features/today/TodayScreen.module.css': 'issue keys',
  './ui/IssueKey.module.css': 'issue keys',
  './ui/Kbd.module.css': 'key caps',
  './ui/base.css': 'the elements code, kbd, pre and samp',
  './ui/field.module.css': 'the fields for a project prefix and a color code',
  './ui/menu.module.css': 'project prefixes in a picker',
}

/** Components that draw code, kbd, pre or samp themselves. An entry no longer needed fails too. */
const ELEMENTS: Record<string, string> = {
  './editor/LinkRows.tsx': 'issue keys',
  './editor/nodes/ChipView.tsx': 'issue keys',
  './editor/nodes/CodeBlockView.tsx': "code, and the parser's message about it",
  './editor/nodes/HTMLBlockView.tsx': 'code',
  './features/issues/project/ProjectView.tsx': "the project's prefix",
  './features/links/BacklinksPanel.tsx': 'issue keys',
  './features/settings/ThemeEditor.tsx': 'color codes and the sample issue keys',
  './features/settings/TokensScreen.tsx': 'access tokens and commands',
  './features/today/ProjectPicker.tsx': 'project prefixes',
  './features/today/TodayScreen.tsx': 'project prefixes',
  './ui/Kbd.tsx': 'key caps',
}

type Files = Record<string, string>
const sheets = import.meta.glob(['./**/*.css', '!./ui/tokens.css'], { query: '?raw', import: 'default', eager: true }) as Files
const code = import.meta.glob(['./**/*.tsx', '!./**/*.test.tsx', '!./**/*.stories.tsx'], { query: '?raw', import: 'default', eager: true }) as Files

const setsFont = (css: string) => /--font-mono|\b(mono|monospace|ui-monospace|menlo|consolas|courier)\b/i.test(css.replace(/\/\*[\s\S]*?\*\//g, ''))
const drawsElement = (tsx: string) => /<(code|kbd|pre|samp)[\s>]|\bas="(code|kbd|pre|samp)"/.test(tsx.replace(/\/\*[\s\S]*?\*\/|^\s*\/\/.*$/gm, ''))
const matching = (files: Files, test: (text: string) => boolean) => Object.keys(files).filter((file) => test(files[file])).sort()

it('sets the monospace font only for keys and code', () => {
  expect(matching(sheets, setsFont), 'not a key or code? Use the normal font, with tabular-nums for numbers').toEqual(Object.keys(SHEETS).sort())
})

it('draws code, kbd, pre and samp only for keys and code', () => {
  expect(matching(code, drawsElement), 'not a key or code? Use a span').toEqual(Object.keys(ELEMENTS).sort())
})

it('reads a font and an element, and not a comment about one', () => {
  expect(setsFont('.a { font-family: var(--font-mono); }')).toBe(true)
  expect(setsFont('.a { font-family: Consolas, monospace; }')).toBe(true)
  expect(setsFont(".a { font-family: 'IBM Plex Mono'; }")).toBe(true)
  expect(setsFont('/* var(--font-mono) */ .a { font-family: var(--font-ui); }')).toBe(false)
  expect(drawsElement('<p><code>{key}</code></p>')).toBe(true)
  expect(drawsElement('<NodeViewContent as="code" />')).toBe(true)
  expect(drawsElement('/** A <code> element. */ <codeFrame />')).toBe(false)
})
