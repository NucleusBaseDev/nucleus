import type { Editor } from '@tiptap/core'
import { activate, expect, test, type Page } from './test.ts'
import { focusEnd, openEditor, savedDoc, slash, textOf, type Doc } from './editor-helpers.ts'
import { cmd, createPage, enterEdit, firstOrg, itemAction } from './kb-helpers.ts'

// FEN-85 acceptance: a Mermaid block (a code block whose language is
// mermaid) shows Source or Diagram; the diagram is drawn by the self-hosted
// mermaid script inside the opaque-origin /html-preview sandbox, which loads
// only when a diagram renders; invalid source shows an inline error the
// user can act on; history shows source only.

const doc = (source: string): Doc => ({
  schemaVersion: 1,
  content: [{ type: 'codeBlock', attrs: { language: 'mermaid' }, ...(source ? { content: [{ type: 'text', text: source }] } : {}) }],
})
const mermaidOf = (d: Doc) => d.content.find((n) => n.type === 'codeBlock' && n.attrs?.language === 'mermaid')

const frameSel = 'iframe[title="Mermaid diagram"]'

/** Counts requests for the mermaid script. */
function scriptLoads(page: Page) {
  const seen = { count: 0 }
  page.on('request', (r) => {
    if (/\/assets\/mermaid\.min-[^/]*\.js$/.test(r.url())) seen.count++
  })
  return seen
}

/** Selects the whole source of the block's code, ready to be replaced by typing. */
async function selectSource(page: Page) {
  const editor = page.getByTestId('editor')
  await editor.getByTestId('mermaid-block').locator('pre code').evaluate(async (code) => {
    // "Edit source" sets the caret in the next animation frame and focuses
    // the editor in the one after. A selection made before that is lost, and
    // typed text goes in at that caret instead (FEN-203).
    for (let i = 0; i < 3; i++) await new Promise(requestAnimationFrame)
    const range = document.createRange()
    range.selectNodeContents(code)
    window.getSelection()?.removeAllRanges()
    window.getSelection()?.addRange(range)
  })
  // The editor learns of a DOM selection from the later selectionchange event.
  await expect
    .poll(() =>
      editor.evaluate((el) => {
        const { from, to, $from } = (el as HTMLElement & { editor: Editor }).editor.state.selection
        return $from.parent.type.name === 'codeBlock' && to > from && to - from === $from.parent.content.size
      }),
    )
    .toBe(true)
}

test.describe('Mermaid diagrams', () => {
  test('insert from the / menu, render in the sandbox, keep the source (M5, M7)', async ({ page }) => {
    const loads = scriptLoads(page)
    const editor = await openEditor(page)
    await focusEnd(page)
    await slash(page, 'mermaid')
    const block = editor.getByTestId('mermaid-block')
    const views = block.getByRole('group', { name: 'Mermaid view' })
    await expect(views.getByRole('button', { name: 'Source' })).toHaveAttribute('aria-pressed', 'true')
    await page.keyboard.type('flowchart TD')
    await page.keyboard.press('Enter')
    await page.keyboard.type('  A-->B')
    const saved = await savedDoc(page, (d) => textOf(mermaidOf(d) ?? { type: 'x' }) === 'flowchart TD\n  A-->B')
    expect(mermaidOf(saved)?.attrs?.language).toBe('mermaid')
    expect(loads.count).toBe(0)

    await activate(views.getByRole('button', { name: 'Diagram' }))
    await expect(views.getByRole('button', { name: 'Diagram' })).toHaveAttribute('aria-pressed', 'true')
    await expect(block.locator('pre')).toBeHidden()
    const frame = block.locator(frameSel)
    await expect(frame).toHaveAttribute('sandbox', 'allow-scripts')
    await expect(frame).toHaveAttribute('src', '/html-preview')
    await expect(page.frameLocator(frameSel).locator('svg').first()).toBeVisible({ timeout: 20000 })
    await expect.poll(() => frame.evaluate((el) => el.clientHeight)).toBeGreaterThan(60)
    expect(loads.count).toBe(1)

    // Read mode draws the diagram; Source shows the stored text.
    await page.reload()
    const read = page.getByTestId('editor').getByTestId('mermaid-block')
    await expect(page.frameLocator(frameSel).locator('svg').first()).toBeVisible({ timeout: 20000 })
    await expect(read.locator('pre')).toBeHidden()
    await activate(read.getByRole('button', { name: 'Source' }))
    await expect(read.locator('pre')).toHaveText('flowchart TD\n  A-->B')
    await expect(page.locator(frameSel)).toHaveCount(0)
    await activate(read.getByRole('button', { name: 'Diagram' }))
    await expect(page.frameLocator(frameSel).locator('svg').first()).toBeVisible({ timeout: 20000 })
  })

  test('invalid source shows an inline error, and fixing it draws the diagram (M6)', async ({ page }) => {
    await openEditor(page, doc('flowchart TD\n  A-->'))
    const block = page.getByTestId('editor').getByTestId('mermaid-block')
    const alert = block.getByRole('alert')
    await expect(alert).toContainText('This diagram has an error.', { timeout: 20000 })
    await expect(alert.getByTestId('mermaid-error-message')).not.toBeEmpty()
    await expect(page.locator(frameSel)).toHaveCount(0)
    await activate(alert.getByRole('button', { name: 'Edit source' }))
    await expect(block.getByRole('button', { name: 'Source' })).toHaveAttribute('aria-pressed', 'true')
    await expect(block.locator('pre')).toBeVisible()
    await expect(page.getByTestId('editor')).toBeFocused()
    await selectSource(page)
    await page.keyboard.insertText('flowchart TD')
    await page.keyboard.press('Enter')
    await page.keyboard.insertText('  A-->B')
    await savedDoc(page, (d) => textOf(mermaidOf(d) ?? { type: 'x' }) === 'flowchart TD\n  A-->B')
    await activate(block.getByRole('button', { name: 'Diagram' }))
    await expect(page.frameLocator(frameSel).locator('svg').first()).toBeVisible({ timeout: 20000 })
    await expect(block.getByRole('alert')).toHaveCount(0)
  })

  test('the source cannot leave the generated document (M7)', async ({ page }) => {
    const source = 'flowchart TD\n  A["</script><script>parent.document.body.dataset.pwned=1;document.body.dataset.ran=1</script>"] --> B'
    await openEditor(page, doc(source))
    await activate(page.getByTestId('edit-toggle'))
    const frame = page.frameLocator(frameSel)
    await expect(frame.locator('svg').first()).toBeVisible({ timeout: 20000 })
    // The frame holds its one inline script and the mermaid script it loaded, nothing the source wrote.
    await expect(frame.locator('script')).toHaveCount(2)
    await expect(frame.locator('body')).not.toHaveAttribute('data-ran', '1')
    await expect(page.locator('body')).not.toHaveAttribute('data-pwned', '1')
  })

  test('an empty block says so, and history shows the source only', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pageId = await createPage(page.request, org, { doc: doc('') })
    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await expect(page.getByTestId('editor').getByTestId('mermaid-block').getByText('Empty diagram')).toBeVisible()
    await enterEdit(page)
    await expect(page.getByTestId('editor').getByTestId('mermaid-block').getByRole('button', { name: 'Source' })).toHaveAttribute('aria-pressed', 'true')

    const source = 'sequenceDiagram\n  Alice->>Bob: hi'
    const versioned = await createPage(page.request, org, { doc: doc(source) })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: versioned })
    await page.goto(`/o/${org.orgId}/page/${versioned}`)
    await expect(page.frameLocator(frameSel).locator('svg').first()).toBeVisible({ timeout: 20000 })
    await activate(await itemAction(page, 'history-toggle'))
    await activate(page.getByTestId('history-row').first())
    const version = page.getByTestId('version-preview')
    await expect(version).toBeVisible()
    await expect(page.locator(frameSel)).toHaveCount(0)
    await expect(version.getByRole('group', { name: 'Mermaid view' })).toHaveCount(0)
    await expect(version.getByTestId('editor-diff')).toContainText('Alice->>Bob: hi')
  })
})
