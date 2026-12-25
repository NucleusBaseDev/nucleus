import { v7 as uuidv7 } from 'uuid'
import { expect, routedTest, test, type Page, skipIn } from './test.ts'
import { BLOCK_ID_RE, blockIds, focusEnd, openEditor, savedDoc, textOf, type Doc, type Node } from './editor-helpers.ts'
import { cmd, enterEdit, firstOrg } from './kb-helpers.ts'

// FEN-83 acceptance: Markdown text pastes as the blocks internal/doc's parser
// makes (through the server), web HTML pastes cleaned of styling, unsafe
// links and scripts, and plain text, code and the editor's own copies keep
// their old behaviour. Synthetic paste events: Firefox gives them no
// clipboardData (test-tool limit, as in editor.spec.ts).

const P1 = '# T\n\n- a\n- b\n\n```go\nx\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n[x](https://e.com)'
const P4 =
  '<h2 style="color:red" class="x">T</h2><p><span style="font-family:Comic">a <b>b</b> <a href="javascript:alert(1)">bad</a> <a href="https://e.com">ok</a></span></p><ul><li>i</li></ul><script>window.__pwned=1</script><img src="x" onerror="window.__pwned=1">'
/** What VS Code puts on the clipboard beside the text: styled div, span and br only. */
const VSCODE_HTML = `<meta charset='utf-8'><div style="color: #cccccc;background-color: #1f1f1f;font-family: Menlo;"><div><span style="color: #569cd6;font-weight: bold;"># T</span></div><br><div><span style="color: #6796e6;">-</span><span> a</span></div></div>`

async function paste(page: Page, data: Record<string, string>) {
  await page.getByTestId('editor').evaluate((el, d) => {
    const dt = new DataTransfer()
    for (const [type, value] of Object.entries(d)) dt.setData(type, value)
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }))
  }, data)
}

/** Counts this page's Markdown conversion requests. */
function conversions(page: Page) {
  const seen = { count: 0 }
  page.on('request', (r) => {
    if (r.method() === 'POST' && r.url().endsWith('/api/v1/paste/markdown')) seen.count++
  })
  return seen
}

const types = (d: Doc) => d.content.map((n) => n.type)

/** The P1 result: heading, bullet list, Go code, table, paragraph with the link. */
function expectP1(d: Doc) {
  expect(types(d)).toEqual(['heading', 'bulletList', 'codeBlock', 'table', 'paragraph'])
  expect(textOf(d.content[0])).toBe('T')
  expect(d.content[2].attrs?.language).toBe('go')
  expect(textOf(d.content[2])).toBe('x')
  const link = d.content[4].content?.[0]
  expect(link?.text).toBe('x')
  expect(link?.marks?.[0]).toMatchObject({ type: 'link', attrs: { href: 'https://e.com' } })
  const ids = blockIds(d)
  expect(ids.every((id) => BLOCK_ID_RE.test(id))).toBe(true)
  expect(new Set(ids).size).toBe(ids.length)
}

test.describe('paste', () => {
  test.beforeEach(({ page }) => {
    skipIn(page, 'firefox', 'synthetic paste events carry no clipboardData in Firefox (test-tool limit)')
  })

  test('Markdown text becomes blocks, kept through save and reload (P1)', async ({ page }) => {
    const seen = conversions(page)
    const editor = await openEditor(page)
    await focusEnd(page)
    await paste(page, { 'text/plain': P1 })
    await expect(editor.getByRole('heading', { name: 'T' })).toBeVisible()
    const saved = await savedDoc(page, (d) => d.content.some((n) => n.type === 'table'))
    expectP1(saved)
    expect(seen.count).toBe(1)
    await page.reload()
    const read = page.getByTestId('editor')
    await expect(read.getByRole('heading', { name: 'T' })).toBeVisible()
    await expect(read.locator('table')).toBeVisible()
    await expect(read.getByRole('link', { name: 'x' })).toHaveAttribute('href', 'https://e.com')
  })

  test('plain text pastes as text without a conversion (P2)', async ({ page }) => {
    const seen = conversions(page)
    await openEditor(page)
    await focusEnd(page)
    await paste(page, { 'text/plain': 'hello\nworld' })
    const saved = await savedDoc(page, (d) => JSON.stringify(d).includes('world'))
    expect(types(saved).every((t) => t === 'paragraph')).toBe(true)
    expect(saved.content.map(textOf).join('|')).toMatch(/hello.*world/)
    expect(seen.count).toBe(0)
  })

  routedTest('Markdown pastes as plain text when the server cannot convert it (P3)', async ({ page }) => {
    await page.route('**/api/v1/paste/markdown', (route) => route.abort())
    await openEditor(page)
    await focusEnd(page)
    await paste(page, { 'text/plain': '# Offline\n\n- item' })
    const saved = await savedDoc(page, (d) => JSON.stringify(d).includes('item'))
    expect(types(saved)).not.toContain('heading')
    expect(types(saved)).not.toContain('bulletList')
    expect(saved.content.map(textOf).join('\n')).toContain('# Offline')
    // The app's live region is always there; nothing may be announced in it.
    await expect(page.getByRole('alert').filter({ hasText: /\S/ })).toHaveCount(0)
  })

  // WebKit: it reports inline styles of pasted HTML against the app’s CSP even in an inert document.
  test('web HTML keeps structure and drops styling, unsafe links and scripts (P4)', { tag: '@webkit' }, async ({ page }) => {
    const seen = conversions(page)
    await openEditor(page)
    await focusEnd(page)
    await paste(page, { 'text/html': P4, 'text/plain': 'T\na b bad ok\ni' })
    const saved = await savedDoc(page, (d) => d.content.some((n) => n.type === 'bulletList'))
    expect(types(saved)).toEqual(['heading', 'paragraph', 'bulletList'])
    expect(saved.content[0].attrs?.level).toBe(2)
    const marks = (saved.content[1].content ?? []).flatMap((t: Node) => (t.marks ?? []).map((m) => `${m.type}:${(m.attrs?.href as string | undefined) ?? ''}`))
    expect(marks).toEqual(['bold:', 'link:https://e.com'])
    expect(JSON.stringify(saved)).not.toMatch(/javascript|Comic|color/)
    expect(await page.evaluate(() => (window as unknown as { __pwned?: number }).__pwned)).toBeUndefined()
    expect(seen.count).toBe(0)
  })

  // WebKit: it reports inline styles of pasted HTML against the app’s CSP even in an inert document.
  test('an editor’s styled-text HTML uses its Markdown text (P5)', { tag: '@webkit' }, async ({ page }) => {
    await openEditor(page)
    await focusEnd(page)
    await paste(page, { 'text/html': VSCODE_HTML, 'text/plain': P1 })
    expectP1(await savedDoc(page, (d) => d.content.some((n) => n.type === 'table')))
  })

  test('code takes pasted Markdown and HTML literally (P6)', async ({ page }) => {
    const seen = conversions(page)
    const editor = await openEditor(page, { schemaVersion: 1, content: [{ type: 'codeBlock', attrs: { language: '' }, content: [{ type: 'text', text: 'start' }] }] })
    await editor.locator('pre').click()
    await page.keyboard.press('End')
    await paste(page, { 'text/plain': '\n# T\n- a', 'text/html': '<h1>T</h1><ul><li>a</li></ul>' })
    const saved = await savedDoc(page, (d) => JSON.stringify(d).includes('- a'))
    expect(types(saved)).toEqual(['codeBlock'])
    expect(textOf(saved.content[0])).toBe('start\n# T\n- a')
    expect(seen.count).toBe(0)
  })

  test('the editor’s own copies paste as before, with fresh ids (P7)', async ({ page }) => {
    const seen = conversions(page)
    const editor = await openEditor(page, { schemaVersion: 1, content: [{ type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text: 'Copied' }] }, { type: 'paragraph' }] })
    await focusEnd(page)
    await paste(page, { 'text/html': '<h2 data-pm-slice="0 0 []">Copied</h2>', 'text/plain': '## Copied' })
    await expect(editor.getByRole('heading', { name: 'Copied' })).toHaveCount(2)
    const saved = await savedDoc(page, (d) => d.content.filter((n) => n.type === 'heading').length === 2)
    const ids = blockIds(saved)
    expect(new Set(ids).size).toBe(ids.length)
    expect(seen.count).toBe(0)
  })

  test('Markdown pastes as blocks into an issue description (P1)', async ({ page }) => {
    const org = await firstOrg(page.request)
    const keyPrefix = 'P' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join('')
    const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Paste', keyPrefix })
    const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Pasted description' })
    await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
    await enterEdit(page)
    await paste(page, { 'text/plain': P1 })
    const editor = page.getByTestId('editor')
    await expect(editor.locator('table')).toBeVisible()
    await expect(page.getByTestId('save-status')).toHaveText('Saved', { timeout: 10000 })
    let stored: Doc | undefined
    await expect
      .poll(async () => {
        stored = (await (await page.request.get(`/api/v1/o/${org.orgId}/issue/${issue.key}`)).json()).issue.description as Doc
        return types(stored).join(',')
      })
      .toBe('heading,bulletList,codeBlock,table,paragraph')
    expectP1(stored!)
    await page.reload()
    await expect(page.getByTestId('editor').getByRole('heading', { name: 'T' })).toBeVisible()
    await expect(page.getByTestId('editor').locator('table')).toBeVisible()
  })
})
