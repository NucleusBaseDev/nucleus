import { chromiumOnly, expect, test } from './test.ts'
import { openEditor, type Doc, type Node } from './editor-helpers.ts'
import { createPage, enterEdit, firstOrg } from './kb-helpers.ts'

// NFR-5 / delivery gate 2: typing stays smooth on a 10,000-word page with
// code blocks, tables and toggles in every section.
// Keystroke → paint is measured in the page: from the keydown to just
// after the next frame is painted (a task posted from requestAnimationFrame
// runs after that frame's paint). The goal is p95 ≤ 16 ms on a dev laptop;
// CI asserts only a coarse ≤ 50 ms guard (AD-26: latency in CI is coarse).

const WORDS = 10_000
const GUARD_MS = 50
const GOAL_MS = 16

function bigDoc(): Doc {
  const vocab = 'nucleus keeps every issue linked to the page that explains it so work and knowledge stay together in one calm place'.split(' ')
  const content: Node[] = []
  let n = 0
  for (let i = 0; n < WORDS; i++) {
    if (i % 20 === 0) {
      const k = i / 20 + 1
      content.push({ type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text: `Section ${k}` }] })
      n += 2
      // Every section also has a code block, a table and a toggle, so per-keystroke
      // whole-document work (highlighting, id checks, table shape) is measured too.
      content.push({
        type: 'codeBlock',
        attrs: { language: 'typescript' },
        content: [{ type: 'text', text: `export function section${k}(n: number): number {\n  // keep it simple\n  return n * ${k}\n}` }],
      })
      const cell = (type: string, text: string): Node => ({ type, content: [{ type: 'text', text }] })
      content.push({
        type: 'table',
        content: [
          { type: 'tableRow', content: [cell('tableHeader', 'Event'), cell('tableHeader', 'Owner')] },
          { type: 'tableRow', content: [cell('tableCell', `event.${k}`), cell('tableCell', 'board')] },
        ],
      })
      content.push({
        type: 'toggle',
        content: [{ type: 'toggleSummary', content: [{ type: 'text', text: `Details ${k}` }] }, { type: 'paragraph', content: [{ type: 'text', text: 'hidden notes' }] }],
      })
      n += 20
    }
    const words = Array.from({ length: 25 }, (_, j) => vocab[(i * 7 + j) % vocab.length])
    n += words.length
    content.push({ type: 'paragraph', content: [{ type: 'text', text: words.join(' ') + '.' }] })
  }
  return { schemaVersion: 1, content }
}

const pct = (xs: number[], p: number) => {
  const s = [...xs].sort((a, b) => a - b)
  return s[Math.min(s.length - 1, Math.ceil((p / 100) * s.length) - 1)]
}

test('typing 200 characters into a 10,000-word page stays within a frame', async ({ page }, info) => {
  chromiumOnly(page, 'the latency budget is measured in Chromium')
  test.setTimeout(90_000)
  const doc = bigDoc()
  const editor = await openEditor(page, doc)
  await expect(editor.locator('h2')).toHaveCount(doc.content.filter((n) => n.type === 'heading').length)
  await expect(editor.locator('pre')).toHaveCount(doc.content.filter((n) => n.type === 'codeBlock').length)

  const target = editor.locator('> p').nth(200)
  await target.scrollIntoViewIfNeeded()
  await target.click()
  await page.keyboard.press('End')

  await page.evaluate(() => {
    const w = window as unknown as { __lat: number[] }
    w.__lat = []
    const ch = new MessageChannel()
    let start = 0
    ch.port1.onmessage = () => w.__lat.push(performance.now() - start)
    document.addEventListener(
      'keydown',
      (e) => {
        start = e.timeStamp
        requestAnimationFrame(() => ch.port2.postMessage(0))
      },
      true,
    )
  })

  const text = 'the quick brown fox jumps over the lazy dog and keeps typing '.repeat(4).slice(0, 200)
  await page.keyboard.type(text, { delay: 30 })
  await expect(target).toContainText(text.trimEnd())

  const lat = await page.evaluate(() => (window as unknown as { __lat: number[] }).__lat)
  expect(lat.length).toBe(200)
  const p50 = pct(lat, 50)
  const p95 = pct(lat, 95)
  const summary = `p50 ${p50.toFixed(1)} ms, p95 ${p95.toFixed(1)} ms over ${lat.length} keystrokes (${info.project.name}; goal p95 ≤ ${GOAL_MS} ms, guard ${GUARD_MS} ms)`
  info.annotations.push({ type: 'typing-latency', description: summary })
  console.log(`typing latency: ${summary}`)
  expect(p95, summary).toBeLessThanOrEqual(GUARD_MS)
})

// The first suggestions after @ show within this time, once the titles are there.
const SUGGEST_MS = 100

test('the issues suggested after @ show at once among 50,000', async ({ page }, info) => {
  chromiumOnly(page, 'the latency budget is measured in Chromium')
  const org = await firstOrg(page.request)
  const issues = Array.from({ length: 50_000 }, (_, i) => ({
    id: `issue-${i}`,
    key: `WEB-${i + 1}`,
    projectId: 'project',
    title: `Fix the menu of screen ${i % 977}`,
    statusCategory: i % 3 ? 'done' : 'unstarted',
    statusName: i % 3 ? 'Done' : 'Todo',
  }))
  await page.route('**/titles', (route) => route.fulfill({ json: { pages: [], issues, projects: [{ id: 'project', name: 'Website' }] } }))
  await page.goto(`/o/${org.orgId}/page/${await createPage(page.request, org)}`)
  await enterEdit(page)
  const options = page.getByTestId('link-suggestions').getByRole('option')
  await page.keyboard.type('@')
  await expect(options).toHaveCount(50)

  // From each key to the frame that shows the list for what has been typed.
  await page.evaluate(() => {
    const w = window as unknown as { __shown: number[] }
    w.__shown = []
    document.addEventListener(
      'keydown',
      (e) => {
        if (e.key.length > 1 || e.key === ' ') return
        const query = e.key === '@' ? '' : e.key
        const look = () => {
          const first = document.querySelector('[data-testid="link-suggestions"] [role="option"]')
          if (first?.textContent?.toLowerCase().includes(query)) w.__shown.push(performance.now() - e.timeStamp)
          else requestAnimationFrame(look)
        }
        requestAnimationFrame(look)
      },
      true,
    )
  })
  for (let round = 1; round <= 5; round++) {
    await page.keyboard.press('Escape')
    await page.keyboard.type(' @menu', { delay: 30 })
    await expect.poll(() => page.evaluate(() => (window as unknown as { __shown: number[] }).__shown.length)).toBeGreaterThanOrEqual(round * 5)
  }
  const shown = await page.evaluate(() => (window as unknown as { __shown: number[] }).__shown)
  const summary = `p50 ${pct(shown, 50).toFixed(1)} ms, p95 ${pct(shown, 95).toFixed(1)} ms over ${shown.length} keys (${info.project.name}; at most ${SUGGEST_MS} ms)`
  info.annotations.push({ type: 'suggestion-latency', description: summary })
  console.log(`suggestion latency: ${summary}`)
  expect(pct(shown, 50), summary).toBeLessThanOrEqual(SUGGEST_MS)
})
