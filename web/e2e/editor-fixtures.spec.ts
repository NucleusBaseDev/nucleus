import { expect, test, type Page, skipIn } from './test.ts'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { focusEnd, openEditor, savedDoc, slash, type Doc } from './editor-helpers.ts'

// Builds each FR-24 block through the UI and writes the tree the editor
// produced to testdata/corpus/browser/<name>.json. internal/doc/browser_test.go
// then proves each passes ParseJSON and round-trips through Markdown (CAP-5).
// A fixture is rewritten only when its shape (ids aside) changed, so runs do
// not churn ids; on CI a missing or changed fixture fails instead, so the committed
// fixtures always exist and match the editor.

const dir = join(import.meta.dirname, '..', '..', 'testdata', 'corpus', 'browser')

function stripIds(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(stripIds)
  if (v && typeof v === 'object') {
    const out: Record<string, unknown> = {}
    for (const [k, x] of Object.entries(v)) {
      if (k === 'attrs') {
        const { id: _id, ...rest } = x as Record<string, unknown>
        if (Object.keys(rest).length) out.attrs = rest
      } else out[k] = stripIds(x)
    }
    return out
  }
  return v
}

function writeFixture(name: string, doc: Doc) {
  mkdirSync(dir, { recursive: true })
  const path = join(dir, `${name}.json`)
  const next = JSON.stringify(doc, null, 2) + '\n'
  if (!existsSync(path)) {
    if (process.env.CI) throw new Error(`testdata/corpus/browser/${name}.json is missing: run make e2e locally and commit it`)
  } else {
    const old = JSON.parse(readFileSync(path, 'utf8'))
    if (JSON.stringify(stripIds(old)) === JSON.stringify(stripIds(doc))) return
    if (process.env.CI) throw new Error(`testdata/corpus/browser/${name}.json is out of date: run make e2e locally and commit it`)
  }
  writeFileSync(path, next)
}

async function build(page: Page, name: string, steps: () => Promise<void>, done: (d: Doc) => boolean) {
  await openEditor(page)
  await focusEnd(page)
  await steps()
  // Let the typed text settle into storage before reading.
  const doc = await savedDoc(page, done)
  writeFixture(name, doc)
}

const json = (d: Doc) => JSON.stringify(d)
const has = (...words: string[]) => (d: Doc) => words.every((w) => json(d).includes(w))

test.describe('browser-produced doc fixtures', () => {
  test.skip(({ isMobile }) => isMobile, 'written once, from the desktop project')

  test('marks, links and hard breaks', async ({ page }) => {
    const k = page.keyboard
    await build(
      page,
      'marks',
      async () => {
        await k.insertText('plain ')
        for (const [key, word] of [
          ['ControlOrMeta+b', 'bold'],
          ['ControlOrMeta+i', 'italic'],
          ['ControlOrMeta+e', 'code'],
          ['ControlOrMeta+Shift+h', 'marked'],
          ['ControlOrMeta+Shift+s', 'struck'],
        ] as const) {
          await k.press(key)
          await k.insertText(word)
          await k.press(key)
          await k.insertText(' and ')
        }
        await k.insertText('a link')
        for (let i = 0; i < 4; i++) await k.press('Shift+ArrowLeft')
        await k.press('ControlOrMeta+Shift+k')
        await page.getByRole('textbox', { name: 'Link address' }).fill('https://example.com/docs')
        await k.press('Enter')
        await expect(page.getByTestId('editor')).toBeFocused()
        await k.press('End')
        await k.insertText('.')
        await k.press('Shift+Enter')
        await k.insertText('second line')
      },
      has('second line', 'example.com/docs'),
    )
  })

  test('headings', async ({ page }) => {
    const k = page.keyboard
    await build(
      page,
      'headings',
      async () => {
        for (const level of [1, 2, 3]) {
          await slash(page, `heading ${level}`)
          await k.insertText(`Heading level ${level}`)
          await k.press('Enter')
        }
        await k.type('## ')
        await k.insertText('Shortcut heading')
        await k.press('Enter')
        await k.insertText('Body text')
      },
      has('Body text'),
    )
  })

  test('lists', async ({ page }) => {
    test.slow()
    const k = page.keyboard
    await build(
      page,
      'lists',
      async () => {
        await slash(page, 'bulleted')
        await k.insertText('bullet one')
        await k.press('Enter')
        await k.press('Tab')
        await k.insertText('nested bullet')
        await k.press('Enter')
        await k.press('Shift+Tab')
        await k.insertText('bullet two')
        await k.press('Enter')
        await k.press('Enter')
        await slash(page, 'numbered')
        await k.insertText('first')
        await k.press('Enter')
        await k.insertText('second')
        await k.press('Enter')
        await k.press('Enter')
        await k.type('3. starts at three')
        await k.press('Enter')
        await k.press('Enter')
        await slash(page, 'check')
        await k.insertText('open task')
        await k.press('Enter')
        await k.insertText('done task')
        await k.press('Enter')
        await k.press('Enter')
        await k.insertText('after the lists')
        await page.getByRole('checkbox', { name: /done task/ }).click()
      },
      (d) => has('after the lists')(d) && json(d).includes('"checked":true'),
    )
  })

  test('quote and divider', async ({ page }) => {
    const k = page.keyboard
    await build(
      page,
      'quote-divider',
      async () => {
        await slash(page, 'quote')
        await k.insertText('quoted words')
        await k.press('Enter')
        await k.press('Enter')
        await slash(page, 'divider')
        await k.insertText('under the rule')
      },
      has('under the rule', 'horizontalRule'),
    )
  })

  test('table', async ({ page }) => {
    const k = page.keyboard
    await build(
      page,
      'table',
      async () => {
        await slash(page, 'table')
        for (const text of ['Event', 'Payload', 'Owner', 'issue.updated', 'id', 'board', 'page.updated', 'id', 'editor']) {
          await k.type(text)
          await k.press('Tab')
        }
        await k.type('extra')
        await page.getByRole('button', { name: 'Row 4 actions' }).click()
        await page.getByRole('menuitem', { name: 'Move row up' }).click()
        await page.getByTestId('editor').locator('th', { hasText: 'Owner' }).click()
        await page.getByRole('button', { name: 'Column 3 actions' }).click()
        await page.getByRole('menuitem', { name: 'Insert column right' }).click()
        await k.type('note')
        await k.press('Shift+Enter')
        await k.type('two lines')
      },
      has('two lines', 'extra'),
    )
  })

  test('code block', async ({ page }) => {
    const k = page.keyboard
    await build(
      page,
      'code',
      async () => {
        await slash(page, 'code')
        const language = page.getByRole('button', { name: 'Code language: Plain text' })
        await language.click()
        await page.getByRole('menuitemradio', { name: 'Go', exact: true }).click()
        await expect(page.getByRole('button', { name: 'Code language: Go' })).toBeFocused()
        await page.getByTestId('editor').locator('pre').click()
        await k.type('func main() {')
        await k.press('Enter')
        await k.type('    x := `raw`  ')
        await k.press('Enter')
        await k.press('Enter')
        await k.type('}')
        await k.press('ControlOrMeta+Enter')
        await k.type('after the code')
      },
      has('func main()', 'after the code', '"language":"go"'),
    )
  })

  test('HTML block', async ({ page }) => {
    await build(page, 'html', async () => {
      await slash(page, 'html')
      await page.getByTestId('editor').getByTestId('html-block').locator('pre').click()
      await page.keyboard.type('<button>Run</button>')
      await page.keyboard.press('Enter')
      await page.keyboard.type('<script>run()</script>')
      await page.keyboard.press('ControlOrMeta+Enter')
      await page.keyboard.type('after HTML')
    }, has('htmlBlock', 'after HTML'))
  })

  test('mermaid diagram', async ({ page }) => {
    const k = page.keyboard
    await build(
      page,
      'mermaid',
      async () => {
        await slash(page, 'mermaid')
        await expect(page.getByRole('button', { name: 'Code language: Mermaid' })).toBeVisible()
        await k.type('flowchart TD')
        await k.press('Enter')
        await k.type('  A-->B')
        await k.press('ControlOrMeta+Enter')
        await k.type('after the diagram')
      },
      has('"language":"mermaid"', 'A-->B', 'after the diagram'),
    )
  })

  test('callouts', async ({ page }) => {
    const k = page.keyboard
    await build(
      page,
      'callouts',
      async () => {
        for (const type of ['Note', 'Tip', 'Important', 'Warning', 'Caution']) {
          await slash(page, `${type.toLowerCase()} callout`)
          await k.insertText(`${type} text`)
          await k.press('Enter')
          await k.press('Enter')
        }
        await k.insertText('after the callouts')
      },
      has('after the callouts', 'CAUTION'),
    )
  })

  test('toggle', async ({ page }) => {
    const k = page.keyboard
    await build(
      page,
      'toggle',
      async () => {
        await slash(page, 'toggle')
        await k.type('Toggle summary')
        await k.press('Enter')
        await k.type('hidden body')
        await k.press('Enter')
        await k.press('Enter')
        await k.type('after the toggle')
      },
      has('after the toggle', 'toggleSummary'),
    )
  })

  test('video embed from a pasted link', async ({ page }) => {
    skipIn(page, 'firefox', 'synthetic paste events carry no clipboardData in Firefox (test-tool limit)')
    await build(
      page,
      'video',
      async () => {
        await page.getByTestId('editor').evaluate((el) => {
          const dt = new DataTransfer()
          dt.setData('text/plain', 'https://www.youtube.com/watch?v=dQw4w9WgXcQ')
          el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }))
        })
        await expect(page.getByRole('button', { name: 'Play YouTube video' })).toBeVisible()
      },
      has('videoEmbed'),
    )
  })
})
