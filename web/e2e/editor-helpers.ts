import { test } from './test.ts'
import { expect, type Page } from '@playwright/test'
import { createPage, enterEdit, firstOrg, type Doc, type DocNode } from './kb-helpers.ts'

export type { Doc } from './kb-helpers.ts'
export type Node = DocNode

export const BLOCK_ID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

export const EMPTY: Doc = { schemaVersion: 1, content: [{ type: 'paragraph' }] }

// The trees each page's editor sent with kb.UpdatePageContent, newest last.
const sent = new WeakMap<Page, Doc[]>()

/**
 * Creates a KB page holding this tree and opens it in edit mode. The trees the editor
 * autosaves are recorded from its requests, so savedDoc sees exactly what
 * the editor produced.
 */
export async function openEditor(page: Page, doc: Doc = EMPTY) {
  const org = await firstOrg(page.request)
  const pageId = await createPage(page.request, org, { doc })
  sent.set(page, [])
  page.on('request', (req) => {
    if (req.method() !== 'POST' || !req.url().endsWith('/api/v1/cmd/kb.UpdatePageContent')) return
    const body = req.postDataJSON() as { payload: { pageId: string; content: Doc } }
    if (body.payload.pageId === pageId) sent.get(page)?.push(body.payload.content)
  })
  // The editor's own ready assertion is what matters; unrelated resources
  // finishing the browser load event can consume the test's time budget.
  await page.goto(`/o/${org.orgId}/page/${pageId}`, { waitUntil: 'domcontentloaded' })
  const editor = page.getByTestId('editor')
  await expect(editor).toBeVisible()
  await enterEdit(page)
  return editor
}

/** Focus the editor with the caret at the end of the document. */
export async function focusEnd(page: Page) {
  const editor = page.getByTestId('editor')
  await editor.focus()
  await page.keyboard.press('ControlOrMeta+End')
}

/** The newest tree the editor autosaved once it satisfies `until` (autosave runs after typing pauses). */
export async function savedDoc(page: Page, until: (d: Doc) => boolean = () => true): Promise<Doc> {
  let doc: Doc | null = null
  await expect
    .poll(
      () => {
        const all = sent.get(page) ?? []
        doc = all.length ? all[all.length - 1] : null
        return !!doc && until(doc)
      },
      { timeout: 5000 },
    )
    .toBe(true)
  return doc!
}

export function walk(nodes: Node[] | undefined, fn: (n: Node) => void) {
  for (const n of nodes ?? []) {
    fn(n)
    walk(n.content, fn)
  }
}

export function blockIds(doc: Doc): string[] {
  const out: string[] = []
  walk(doc.content, (n) => {
    if (n.attrs && 'id' in n.attrs) out.push(n.attrs.id as string)
  })
  return out
}

export function textOf(n: Node): string {
  return n.text ?? (n.content ?? []).map(textOf).join('')
}

/** Run the `/` menu: type the query, then tap the first match or press Enter. */
export async function slash(page: Page, query: string) {
  await page.keyboard.type('/')
  await expect(page.getByTestId('slash-menu')).toBeVisible()
  // The slash key opens the menu. Insert the query as text in one operation
  // so each character does not require a keyboard round trip under load.
  await page.keyboard.insertText(query)
  if (test.info().project.use.hasTouch) await page.getByTestId('slash-menu').getByRole('option').first().tap()
  else await page.keyboard.press('Enter')
  await expect(page.getByTestId('slash-menu')).toHaveCount(0)
}
