import { expect, type Page } from '@playwright/test'
import { PROOF_STORAGE_KEY as STORAGE_KEY } from '../src/features/editor-proof/key.ts'
export const BLOCK_ID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

export interface Node {
  type: string
  attrs?: Record<string, unknown>
  content?: Node[]
  text?: string
  marks?: { type: string; attrs?: Record<string, unknown> }[]
}
export interface Doc {
  schemaVersion: number
  content: Node[]
}

export const EMPTY: Doc = { schemaVersion: 1, content: [{ type: 'paragraph' }] }

/** Open /editor with this tree stored (the proof page reads local storage). */
export async function openEditor(page: Page, doc: Doc = EMPTY) {
  await page.addInitScript(
    ([key, value]) => {
      // Only the first load of the test gets the seed; reloads keep what the page saved.
      if (!sessionStorage.getItem('seeded')) {
        localStorage.setItem(key, value)
        sessionStorage.setItem('seeded', '1')
      }
    },
    [STORAGE_KEY, JSON.stringify(doc)] as const,
  )
  await page.goto('/editor')
  const editor = page.getByTestId('editor')
  await expect(editor).toBeVisible()
  return editor
}

/** Focus the editor with the caret at the end of the document. */
export async function focusEnd(page: Page) {
  const editor = page.getByTestId('editor')
  await editor.focus()
  await page.keyboard.press('ControlOrMeta+End')
}

/** The tree the page saved once it contains `until` (local storage is written after typing pauses). */
export async function savedDoc(page: Page, until: (d: Doc) => boolean = () => true): Promise<Doc> {
  let doc: Doc | null = null
  await expect
    .poll(
      async () => {
        const raw = await page.evaluate((k) => localStorage.getItem(k), STORAGE_KEY)
        doc = raw ? (JSON.parse(raw) as Doc) : null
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

/** Run the `/` menu: type the query and press Enter. */
export async function slash(page: Page, query: string) {
  await page.keyboard.type('/')
  await expect(page.getByTestId('slash-menu')).toBeVisible()
  await page.keyboard.type(query)
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('slash-menu')).toHaveCount(0)
}
