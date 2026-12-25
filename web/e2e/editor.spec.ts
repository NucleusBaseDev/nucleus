import { activate, expect, routedTest, test, type Page, skipIn } from './test.ts'
import { BLOCK_ID_RE, blockIds, focusEnd, openEditor, savedDoc, slash, textOf, type Doc, type Node } from './editor-helpers.ts'
import { SAMPLE_DOC } from './sample-doc.ts'
import { enterEdit } from './kb-helpers.ts'

const para = (text: string): Node => ({ type: 'paragraph', content: [{ type: 'text', text }] })
const code = (text: string): Node => ({ type: 'codeBlock', attrs: { language: '' }, content: [{ type: 'text', text }] })
const doc = (...content: Node[]): Doc => ({ schemaVersion: 1, content })

const isPhone = (name: string) => name === 'phone-touch'

async function visibleHandles(page: Page) {
  return page.getByTestId('block-handle').evaluateAll((els) => els.filter((e) => getComputedStyle(e).visibility === 'visible').length)
}

test.describe('editor', () => {
  test('a page holding a sample of every block renders them all', async ({ page }) => {
    const editor = await openEditor(page, SAMPLE_DOC)
    await expect(editor.locator('table')).toBeVisible()
    await expect(editor.locator('pre')).toContainText('export function greet')
    await expect(editor.locator('[data-callout]')).toHaveCount(2)
    await expect(editor.locator('ul[data-type="taskList"]')).toBeVisible()
    await expect(editor.getByTestId('video-block')).toBeVisible()
    await expect(editor.getByTestId('attachment-block')).toBeVisible()
    await expect(editor.getByRole('button', { name: 'Download' })).toBeDisabled()
    await expect(editor.getByText('This file is gone or you don’t have access to it.')).toBeVisible()
    await expect(editor.getByTestId('image-block')).toBeVisible()
    // Its references name ids that exist nowhere: the chips show the target as missing (story 8).
    await expect(editor.getByText('Missing issue')).toBeVisible()
    await expect(editor.getByText('Missing page').first()).toBeVisible()
  })

  routedTest('HTML block saves source and runs in an isolated preview', async ({ page }) => {
    const source = `<button id="go" onclick="this.textContent='clicked'">Run</button><script>
      try { parent.document.body.dataset.compromised = 'yes' } catch { document.body.dataset.parentBlocked = 'yes' }
      try { top.location.href = 'https://example.test/escape' } catch { document.body.dataset.topBlocked = 'yes' }
      fetch('/api/v1/session?html-probe=1', { credentials: 'include' }).catch(() => {});
      fetch('https://example.test/resource').then(r => r.text()).then(t => document.body.dataset.external = t);
      const worker = new Worker(URL.createObjectURL(new Blob(['postMessage("worker-ok")'], {type:'text/javascript'}))); worker.onmessage = (event) => document.body.dataset.worker = event.data;
      const script = document.createElement('script'); script.src = URL.createObjectURL(new Blob(['document.body.dataset.blobScript="yes"'], {type:'text/javascript'})); document.head.appendChild(script);
    </script>`.replace(/\n\s*/g, '')
    let cookie = 'not observed'
    page.on('request', (request) => {
      if (request.url().includes('html-probe=1')) void request.allHeaders().then((headers) => { cookie = headers.cookie ?? '' })
    })
    await page.route('https://example.test/resource', (route) => route.fulfill({ body: 'loaded', headers: { 'Access-Control-Allow-Origin': '*' } }))
    const editor = await openEditor(page)
    await focusEnd(page)
    await slash(page, 'html')
    const block = editor.getByTestId('html-block')
    await block.locator('pre').click()
    await page.keyboard.insertText(source)
    const saved = await savedDoc(page, (d) => d.content.some((n) => n.type === 'htmlBlock' && textOf(n) === source))
    expect(saved.content.find((n) => n.type === 'htmlBlock')?.attrs?.id).toMatch(BLOCK_ID_RE)
    await block.getByRole('button', { name: 'Run preview' }).click()
    const frame = page.frameLocator('iframe[title="HTML preview"]')
    await expect(frame.locator('body')).toHaveAttribute('data-parent-blocked', 'yes')
    await expect(frame.locator('body')).toHaveAttribute('data-top-blocked', 'yes')
    await expect(frame.locator('body')).toHaveAttribute('data-external', 'loaded')
    await expect(frame.locator('body')).toHaveAttribute('data-worker', 'worker-ok')
    await expect(frame.locator('body')).toHaveAttribute('data-blob-script', 'yes')
    await frame.locator('#go').click()
    await expect(frame.locator('#go')).toHaveText('clicked')
    await block.getByRole('button', { name: 'Refresh preview' }).click()
    await expect(frame.locator('#go')).toHaveText('Run')
    await block.getByRole('button', { name: 'Close preview' }).click()
    await expect(page.locator('iframe[title="HTML preview"]')).toHaveCount(0)
    await expect.poll(() => cookie).toBe('')
    await expect(page.locator('body')).not.toHaveAttribute('data-compromised', 'yes')
    cookie = 'not observed'
    await page.reload()
    const readBlock = page.getByTestId('editor').getByTestId('html-block')
    await expect(readBlock.locator('pre')).toBeHidden()
    await expect(readBlock.locator('pre')).toHaveAttribute('aria-hidden', 'true')
    await expect(readBlock.getByRole('button', { name: /preview/i })).toHaveCount(0)
    await expect(frame.locator('body')).toHaveAttribute('data-parent-blocked', 'yes')
    await expect(frame.locator('body')).toHaveAttribute('data-top-blocked', 'yes')
    await expect(frame.locator('body')).toHaveAttribute('data-external', 'loaded')
    await expect.poll(() => cookie).toBe('')
    const readonlyButton = page.frameLocator('iframe[title="HTML preview"]').locator('#go')
    await readonlyButton.click()
    await expect(readonlyButton).toHaveText('clicked')
    await enterEdit(page)
    await expect(readBlock.locator('pre')).toHaveText(source)
    await expect(page.locator('iframe[title="HTML preview"]')).toHaveCount(0)
    await readBlock.locator('pre').click()
    await readBlock.locator('pre code').evaluate((code) => {
      const range = document.createRange()
      range.selectNodeContents(code)
      range.collapse(false)
      window.getSelection()?.removeAllRanges()
      window.getSelection()?.addRange(range)
    })
    await page.keyboard.insertText('<p>Latest source</p>')
    const latest = `${source}<p>Latest source</p>`
    const updated = await savedDoc(page, (d) => d.content.some((n) => n.type === 'htmlBlock' && textOf(n) === latest))
    expect(updated.content.find((n) => n.type === 'htmlBlock')?.attrs?.id).toBe(saved.content.find((n) => n.type === 'htmlBlock')?.attrs?.id)
    await page.getByTestId('edit-toggle').click()
    await expect(frame.getByText('Latest source')).toBeVisible()
    await enterEdit(page)
    await page.keyboard.press('ControlOrMeta+z')
    await expect(readBlock.locator('pre')).toHaveText(source)
    await page.keyboard.press('ControlOrMeta+Shift+z')
    await expect(readBlock.locator('pre')).toHaveText(latest)
    await page.getByTestId('edit-toggle').click()
    await expect(frame.getByText('Latest source')).toBeVisible()
    await page.reload()
    await expect(frame.getByText('Latest source')).toBeVisible()
    await enterEdit(page)
    await expect(readBlock.locator('pre')).toHaveText(latest)
  })

  test('HTML read preview replaces an edit preview when their keys collide', async ({ page }) => {
    const editor = await openEditor(page, doc({ type: 'htmlBlock', content: [{ type: 'text', text: 'Old preview' }] }))
    const block = editor.getByTestId('html-block')
    await block.getByRole('button', { name: 'Run preview' }).click()
    const frame = page.frameLocator('iframe[title="HTML preview"]')
    await expect(frame.locator('body')).toHaveText('Old preview')
    await block.locator('pre').click()
    await block.locator('pre code').evaluate((code) => {
      const range = document.createRange()
      range.selectNodeContents(code)
      window.getSelection()?.removeAllRanges()
      window.getSelection()?.addRange(range)
    })
    await page.keyboard.insertText('1')
    await expect(block.locator('pre')).toHaveText('1')
    await page.getByTestId('edit-toggle').click()
    await expect(frame.locator('body')).toHaveText('1')
  })

  test('HTML can measure its viewport during initialization', async ({ page }) => {
    const source = `<body><script>document.body.dataset.viewport = window.innerWidth + 'x' + window.innerHeight</script></body>`
    await openEditor(page, doc({ type: 'htmlBlock', content: [{ type: 'text', text: source }] }))
    await page.getByTestId('edit-toggle').click()
    const body = page.frameLocator('iframe[title="HTML preview"]').locator('body')
    await expect(body).toHaveAttribute('data-viewport', /^[1-9]\d*x[1-9]\d*$/)
  })

  test('read-only HTML previews fit content independently as it changes and reflows', async ({ page }) => {
    skipIn(page, 'firefox', 'the test builds a MessageEvent whose source is a sandboxed frame, which Firefox rejects (test-tool limit)')
    const long = `<style>body{margin:17px} #content{height:900px} #overflow{position:absolute;top:1050px;height:70px} @media(max-width:400px){#content{height:1300px}}</style><button id="toggle" onclick="document.querySelector('#content').style.height='40px';document.querySelector('#overflow').remove();document.querySelector('#late').remove()">Shrink</button><div id="content"></div><div id="overflow">Bottom</div><script>setTimeout(()=>{const p=document.createElement('p');p.id='late';p.style.height='1500px';document.body.appendChild(p)},500)</script>`
    const short = '<p style="width:2000px">Short preview</p>'
    const editor = await openEditor(page, doc(...[long, short].map((text) => ({ type: 'htmlBlock', content: [{ type: 'text', text }] }))))
    await page.getByTestId('edit-toggle').click()
    const frames = editor.locator('iframe[title="HTML preview"]')
    const first = frames.nth(0)
    const second = frames.nth(1)
    const firstContent = first.contentFrame()
    await expect(firstContent.locator('#late')).toHaveCount(1)
    await expect.poll(() => first.evaluate((el) => el.clientHeight)).toBeGreaterThan(2400)
    await expect.poll(() => second.evaluate((el) => el.clientHeight)).toBeLessThan(100)
    const otherHeight = await second.evaluate((el) => el.clientHeight)
    await firstContent.locator('#overflow').scrollIntoViewIfNeeded()
    expect(await page.locator('#content').evaluate((el) => el.scrollTop)).toBeGreaterThan(0)
    await firstContent.locator('#toggle').click()
    await expect.poll(() => first.evaluate((el) => el.clientHeight)).toBeLessThan(300)
    expect(await second.evaluate((el) => el.clientHeight)).toBe(otherHeight)

    // Messages from the parent, a different frame, or with invalid dimensions are ignored.
    await page.evaluate(() => {
      const frames = document.querySelectorAll<HTMLIFrameElement>('iframe[title="HTML preview"]')
      for (const data of [null, { type: 'nucleus-html-preview-height', height: -1 }, { type: 'nucleus-html-preview-height', height: 1000001 }, { type: 'nucleus-html-preview-height', height: '800' }, { type: 'nucleus-html-preview-height', height: Infinity }, { type: 'nucleus-html-preview-height', height: NaN }, { type: 'nucleus-html-preview-height', height: 12.5 }]) {
        window.dispatchEvent(new MessageEvent('message', { source: frames[1].contentWindow, origin: 'null', data }))
      }
      window.dispatchEvent(new MessageEvent('message', { source: window, origin: 'null', data: { type: 'nucleus-html-preview-height', height: 9999 } }))
    })
    await page.waitForTimeout(250)
    expect(await second.evaluate((el) => el.clientHeight)).toBe(otherHeight)
    expect(await first.evaluate((el) => el.clientHeight)).toBeLessThan(300)

    await firstContent.locator('#content').evaluate((el) => { el.style.height = '' })
    await page.setViewportSize({ width: 320, height: 700 })
    await expect.poll(() => first.evaluate((el) => el.clientHeight)).toBeGreaterThan(1300)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
  })

  test('read-only HTML includes an explicitly sized body and tracks its changes', async ({ page }) => {
    const source = `<style>body { height: 900px; margin: 20px }</style><button onclick="document.body.style.height='80px'">Shrink body</button>`
    const editor = await openEditor(page, doc({ type: 'htmlBlock', content: [{ type: 'text', text: source }] }))
    await page.getByTestId('edit-toggle').click()
    const frame = editor.locator('iframe[title="HTML preview"]')
    await expect.poll(() => frame.evaluate((el) => el.clientHeight)).toBeGreaterThanOrEqual(940)
    await frame.contentFrame().getByRole('button', { name: 'Shrink body' }).click()
    await expect.poll(() => frame.evaluate((el) => el.clientHeight)).toBeLessThan(150)
  })

  test('read-only HTML measures visible bounds without viewport feedback or clipped overflow', async ({ page }) => {
    const sources = [
      '<style>body{height:100vh;margin:20px}</style><p>Viewport body</p>',
      '<style>body::after{content:"";display:block;height:700px}</style><p>Generated</p>',
      '<div style="position:fixed;top:200px;height:50px">Fixed</div>',
      '<div style="height:60px;overflow:hidden"><div><div style="height:900px">Clipped</div></div></div>',
      '<script>Element.prototype.computedStyleMap=undefined</script><style>body{height:900px}</style>Fallback',
      '<div style="position:fixed;top:0;height:900px">Tall fixed content</div>',
      '<div style="position:fixed;bottom:-20px;height:40px">Bottom fixed content</div>',
      '<div style="position:fixed;top:0;height:100vh">Viewport fixed content</div>',
    ]
    const editor = await openEditor(page, doc(...sources.map((text) => ({ type: 'htmlBlock', content: [{ type: 'text', text }] }))))
    await page.getByTestId('edit-toggle').click()
    const frames = editor.locator('iframe[title="HTML preview"]')
    const height = (index: number) => frames.nth(index).evaluate((el) => el.clientHeight)
    await expect.poll(() => height(1)).toBeGreaterThan(700)
    await expect.poll(() => height(2)).toBeGreaterThanOrEqual(250)
    await expect.poll(() => height(3)).toBeLessThan(100)
    await expect.poll(() => height(4)).toBeGreaterThanOrEqual(900)
    await expect.poll(() => height(5)).toBeGreaterThanOrEqual(900)
    const initial = await height(0)
    const fixedBottom = await height(6)
    const fixedViewport = await height(7)
    await page.waitForTimeout(1200)
    expect(await height(0)).toBeLessThanOrEqual(initial + 2)
    expect(await height(0)).toBeLessThan(500)
    expect(await height(6)).toBeLessThanOrEqual(fixedBottom + 2)
    expect(await height(7)).toBeLessThanOrEqual(fixedViewport + 2)
  })

  test('read-only HTML follows position animation and replacement documents', async ({ page }) => {
    const animated = `<style>#moving{position:absolute;left:200px;top:10px;height:30px;transition:top 0.15s linear}</style><button onclick="document.querySelector('#moving').style.top='800px'">Move</button><div id="moving">Moving</div>`
    const replacement = `<button onclick="document.open();document.write('<div id=&quot;replaced&quot; style=&quot;height:900px&quot;>Replacement</div>');document.close()">Replace</button>`
    const editor = await openEditor(page, doc(...[animated, replacement].map((text) => ({ type: 'htmlBlock', content: [{ type: 'text', text }] }))))
    await page.getByTestId('edit-toggle').click()
    const frames = editor.locator('iframe[title="HTML preview"]')
    await frames.nth(0).contentFrame().getByRole('button', { name: 'Move' }).click()
    await expect.poll(() => frames.nth(0).evaluate((el) => el.clientHeight)).toBeGreaterThanOrEqual(830)
    await frames.nth(1).contentFrame().getByRole('button', { name: 'Replace' }).click()
    await expect(frames.nth(1).contentFrame().getByText('Replacement')).toBeVisible()
    await expect.poll(() => frames.nth(1).evaluate((el) => el.clientHeight)).toBeGreaterThanOrEqual(900)
    await frames.nth(1).contentFrame().locator('#replaced').evaluate((el) => { el.style.height = '40px' })
    await expect.poll(() => frames.nth(1).evaluate((el) => el.clientHeight)).toBeLessThan(100)
  })

  routedTest('read-only HTML grows when an image loads later', async ({ page }) => {
    await page.route('https://example.test/tall-preview.svg', async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 800))
      await route.fulfill({ contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="20" height="800"></svg>' })
    })
    const editor = await openEditor(page, doc({ type: 'htmlBlock', content: [{ type: 'text', text: '<img src="https://example.test/tall-preview.svg" alt="Tall image">' }] }))
    await page.getByTestId('edit-toggle').click()
    const frame = editor.locator('iframe[title="HTML preview"]')
    await expect.poll(() => frame.evaluate((el) => el.clientHeight)).toBeGreaterThanOrEqual(800)
    for (const theme of ['light', 'dark']) {
      await page.evaluate((value) => { document.documentElement.dataset.theme = value }, theme)
      await expect(frame.contentFrame().getByAltText('Tall image')).toBeVisible()
      expect(await frame.evaluate((el) => el.clientHeight)).toBeGreaterThanOrEqual(800)
    }
  })

  routedTest('empty HTML is compact and a failed shell can be retried', async ({ page }) => {
    const editor = await openEditor(page, doc({ type: 'htmlBlock' }))
    const block = editor.getByTestId('html-block')
    await page.getByTestId('edit-toggle').click()
    await expect(block.getByText('Empty HTML block')).toBeVisible()
    await expect(page.locator('iframe[title="HTML preview"]')).toHaveCount(0)
    await enterEdit(page)
    await block.locator('pre').click()
    await page.keyboard.insertText('<p>Recovered</p>')
    let failed = false
    await page.route('**/html-preview', (route) => {
      if (!failed) {
        failed = true
        return route.fulfill({ status: 503, body: 'unavailable' })
      }
      return route.continue()
    })
    await page.getByTestId('edit-toggle').click()
    await expect(block.getByRole('alert')).toContainText('HTML could not load.', { timeout: 8000 })
    await expect(page.locator('iframe[title="HTML preview"]')).toHaveCount(0)
    await block.getByRole('button', { name: 'Retry' }).click()
    await expect(page.frameLocator('iframe[title="HTML preview"]').getByText('Recovered')).toBeVisible()
    await expect(block.getByRole('alert')).toHaveCount(0)
  })

  test('HTML source retains line breaks and supports undo', async ({ page }) => {
    const editor = await openEditor(page)
    await focusEnd(page)
    await slash(page, 'html')
    const source = editor.getByTestId('html-block').locator('pre')
    await source.click()
    await page.keyboard.type('<div>')
    await page.keyboard.press('Enter')
    await page.keyboard.type('hello')
    await page.keyboard.press('Enter')
    await page.keyboard.type('</div>')
    await page.keyboard.press('Enter')
    await savedDoc(page, (d) => d.content.some((n) => n.type === 'htmlBlock' && textOf(n) === '<div>\nhello\n</div>\n'))
    await page.keyboard.type('changed')
    await page.keyboard.press('ControlOrMeta+z')
    await expect(source).not.toContainText('changed')
  })

  // WebKit: a list scrolling under a resting mouse sends pointer events, which stole the keyboard’s focus.
  test('code language picker preserves unknown values and supports keyboard selection', { tag: '@webkit' }, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const language = 'custom-language-with-a-very-long-identifier-for-display'
    const editor = await openEditor(page, doc({ ...code('some code'), attrs: { language } }))
    // The open menu hides the page behind it from the role tree.
    const trigger = editor.getByRole('button', { name: /^Code language: /, includeHidden: true })
    await expect(trigger).toHaveAccessibleName(`Code language: ${language}`)
    for (const theme of ['light', 'dark']) {
      await page.evaluate((value) => { document.documentElement.dataset.theme = value }, theme)
      await trigger.focus()
      await page.keyboard.press('Enter')
      const list = page.getByRole('menu')
      await expect(list).toBeVisible()
      const unknown = list.getByRole('menuitemradio', { name: language })
      await expect(unknown).toHaveAttribute('aria-checked', 'true')
      const label = unknown.getByTestId('language-option-text')
      expect(await label.evaluate((el) => el.scrollWidth <= el.clientWidth && el.clientHeight > parseFloat(getComputedStyle(el).lineHeight))).toBe(true)
      const [triggerBox, listBox] = await Promise.all([trigger.boundingBox(), list.boundingBox()])
      expect(Math.abs(triggerBox!.width - listBox!.width)).toBeLessThanOrEqual(1)
      expect(await list.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true)
      await page.keyboard.press('Escape')
      await expect(trigger).toBeFocused()
      await expect(trigger).toHaveAccessibleName(`Code language: ${language}`)
    }
    await trigger.click()
    await page.getByRole('menuitemradio', { name: 'Plain text' }).click()
    await expect(trigger).toContainText('Plain text')
    await savedDoc(page, (d) => d.content.some((n) => n.type === 'codeBlock' && n.attrs?.language === ''))
    await trigger.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('menu')).toBeVisible()
    await page.keyboard.press('Home')
    await expect(page.getByRole('menuitemradio', { name: 'Plain text' })).toBeFocused()
    await page.keyboard.press('End')
    await expect(page.getByRole('menuitemradio', { name: 'YAML' })).toBeFocused()
    for (const name of ['TypeScript', 'SQL', 'Rust', 'Python']) {
      await page.keyboard.press('ArrowUp')
      await expect(page.getByRole('menuitemradio', { name })).toBeFocused()
    }
    await page.keyboard.press('Enter')
    await expect(trigger).toContainText('Python')
    await expect(trigger).toHaveAccessibleName('Code language: Python')
    await savedDoc(page, (d) => d.content.some((n) => n.type === 'codeBlock' && n.attrs?.language === 'python'))
  })

  test('attachment explanation fits a narrow viewport', async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const editor = await openEditor(page, SAMPLE_DOC)
    const card = editor.getByTestId('attachment-card')
    const reason = card.getByText('This file is gone or you don’t have access to it.')
    await expect(reason).toBeVisible()
    await expect(card.getByRole('button', { name: 'Download' })).toBeDisabled()
    const fits = await card.evaluate((el) => el.scrollWidth <= el.clientWidth)
    const [cardBox, reasonBox] = await Promise.all([card.boundingBox(), reason.boundingBox()])
    expect(fits).toBe(true)
    expect(reasonBox!.x).toBeGreaterThanOrEqual(cardBox!.x)
    expect(reasonBox!.x + reasonBox!.width).toBeLessThanOrEqual(cardBox!.x + cardBox!.width)
  })

  test('clicking an empty code block places a caret and keeps typed text', async ({ page }) => {
    const editor = await openEditor(page)
    await focusEnd(page)
    await slash(page, 'code')
    const block = editor.locator('pre')
    await block.click()
    await page.keyboard.type('first line')
    await expect(block).toHaveText('first line')
    await page.keyboard.press('Enter')
    await page.keyboard.type('second line')
    await savedDoc(page, (d) => JSON.stringify(d).includes('first line\\nsecond line'))
    await editor.getByRole('button', { name: 'Code language: Plain text' }).click()
    await page.getByRole('menuitemradio', { name: 'Go', exact: true }).click()
    await block.click()
    await page.keyboard.press('End')
    await page.keyboard.type('!')
    await expect(block).toContainText('first line')
    await expect(block).toContainText('second line!')
    await savedDoc(page, (d) => JSON.stringify(d).includes('second line!'))
  })

  test('images and chips stay selected without dots, and a selected divider changes color', async ({ page }) => {
    const chip: Node = { type: 'paragraph', content: [{ type: 'text', text: 'see ' }, { type: 'pageLink', attrs: { pageId: '019a0000-0000-7000-8000-0000000000a1', text: 'Architecture' } }] }
    const editor = await openEditor(page, doc(chip, { type: 'horizontalRule' }, { type: 'image', attrs: { src: 'nucleus://file/019a0000-0000-7000-8000-0000000000f1', alt: 'A diagram' } }, para('end')))
    const clear = 'rgba(0, 0, 0, 0)'
    const image = editor.getByTestId('image-block')
    await image.locator('figure').click()
    await expect(image).toHaveAttribute('data-active', 'true')
    expect(await image.evaluate((el) => getComputedStyle(el, '::after').content)).toBe('none')

    const rule = editor.locator('hr')
    const plain = await rule.evaluate((el) => getComputedStyle(el).backgroundColor)
    await rule.click()
    await expect(rule).toHaveClass(/ProseMirror-selectednode/)
    const jade = await rule.evaluate((el) => getComputedStyle(el).backgroundColor)
    expect(jade).not.toBe(plain)

    // From the text before it, one arrow selects the chip.
    await editor.locator('p').first().click({ position: { x: 2, y: 5 } })
    await page.keyboard.press('Home')
    for (let i = 0; i < 5; i++) await page.keyboard.press('ArrowRight')
    const selected = editor.locator('[data-testid="page-chip"][data-active]').getByRole('link')
    await expect(selected).toHaveCount(1)
    expect(await selected.evaluate((el) => getComputedStyle(el, '::before').content)).toBe('none')

    await page.emulateMedia({ forcedColors: 'active' })
    await rule.click()
    await expect(rule).toHaveClass(/ProseMirror-selectednode/)
    const surface = await page.locator('body').evaluate((el) => getComputedStyle(el).backgroundColor)
    const high = await rule.evaluate((el) => getComputedStyle(el).backgroundColor)
    expect([clear, surface]).not.toContain(high)
  })

  test('/ then "tab" and Enter inserts a table with the caret in its first cell', async ({ page }) => {
    await openEditor(page)
    await focusEnd(page)
    await slash(page, 'tab')
    const table = page.getByTestId('editor').locator('table')
    await expect(table).toBeVisible()
    await page.keyboard.type('Name')
    await expect(table.locator('th').first()).toHaveText('Name')
    const saved = await savedDoc(page, (d) => d.content.some((n) => n.type === 'table'))
    expect(saved.content.find((n) => n.type === 'table')!.content![0].content![0].type).toBe('tableHeader')
  })

  test('Esc closes the / menu and keeps the / as text', async ({ page }) => {
    const editor = await openEditor(page)
    await focusEnd(page)
    await page.keyboard.type('/')
    await expect(page.getByTestId('slash-menu')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('slash-menu')).toHaveCount(0)
    await expect(editor.locator('p').first()).toHaveText('/')
  })

  test('the / menu offers only blocks that apply at the caret and closes when nothing matches', async ({ page }) => {
    const cell = (type: string, text: string): Node => ({ type, content: [{ type: 'text', text }] })
    const table: Node = {
      type: 'table',
      content: [
        { type: 'tableRow', content: [cell('tableHeader', 'H')] },
        { type: 'tableRow', content: [cell('tableCell', 'c')] },
      ],
    }
    const editor = await openEditor(page, doc(para('chip line'), table))
    await editor.locator('td').click()
    await page.keyboard.press('End')
    await page.keyboard.type(' /')
    const menu = page.getByTestId('slash-menu')
    await expect(menu).toBeVisible()
    // In a cell, text blocks cannot change type; new blocks go after the table.
    await expect(menu.getByRole('option', { name: /Heading 1/ })).toHaveCount(0)
    await expect(menu.getByRole('option', { name: /Divider/ })).toHaveCount(1)
    await page.keyboard.type('zzz')
    await expect(menu).toHaveCount(0)
    await expect(editor.locator('td')).toHaveText('c /zzz')

    // Code block on a line with content goes after it and keeps the line.
    await editor.locator('p', { hasText: 'chip line' }).click()
    await page.keyboard.press('End')
    await page.keyboard.type(' ')
    await slash(page, 'code')
    await expect(editor.locator('p').first()).toHaveText('chip line')
    await expect(editor.locator('pre')).toHaveCount(1)
  })

  test('Markdown shortcuts make headings, lists, quotes, code and dividers', async ({ page }) => {
    const editor = await openEditor(page)
    await focusEnd(page)
    await page.keyboard.type('# Title')
    await page.keyboard.press('Enter')
    await page.keyboard.type('- bullet')
    await page.keyboard.press('Enter')
    await page.keyboard.press('Enter')
    await page.keyboard.type('1. one')
    await page.keyboard.press('Enter')
    await page.keyboard.press('Enter')
    await page.keyboard.type('[] task')
    await page.keyboard.press('Enter')
    await page.keyboard.press('Enter')
    await page.keyboard.type('> quote')
    await page.keyboard.press('Enter')
    await page.keyboard.press('Enter')
    await page.keyboard.type('---')
    await page.keyboard.type('```')
    await page.keyboard.press('Enter')
    await page.keyboard.type('x := 1')
    await expect(editor.locator('h1')).toHaveText('Title')
    await expect(editor.locator('ul:not([data-type]) li')).toHaveText('bullet')
    await expect(editor.locator('ol li')).toHaveText('one')
    await expect(editor.locator('ul[data-type="taskList"] li')).toHaveText(/task/)
    await expect(editor.locator('blockquote')).toHaveText('quote')
    await expect(editor.locator('hr')).toHaveCount(1)
    await expect(editor.locator('pre')).toHaveText('x := 1')
  })

  test('the toolbar shows only on a selection and formats it', async ({ page }) => {
    const editor = await openEditor(page)
    await focusEnd(page)
    await page.keyboard.type('hello world')
    await expect(page.getByTestId('toolbar')).toHaveCount(0)
    for (let i = 0; i < 5; i++) await page.keyboard.press('Shift+ArrowLeft')
    const toolbar = page.getByRole('toolbar', { name: 'Formatting' })
    await expect(toolbar).toBeVisible()
    await expect(toolbar.getByRole('button')).toHaveText(['B', 'I', '', '', '', ''])
    // Story 8: the toolbar ends with the Issue link button.
    await expect(toolbar.getByRole('button', { name: 'Link to issue' })).toBeVisible()
    await toolbar.getByRole('button', { name: 'Bold' }).click()
    await expect(editor.locator('strong')).toHaveText('world')
    await expect(toolbar.getByRole('button', { name: 'Bold' })).toHaveAttribute('aria-pressed', 'true')
    await page.keyboard.press('ControlOrMeta+i')
    await expect(editor.locator('em')).toHaveText('world')
    await page.keyboard.press('ControlOrMeta+e')
    await expect(editor.locator('p code')).toHaveText('world')
    await page.keyboard.press('ControlOrMeta+Shift+h')
    await expect(editor.locator('mark')).toHaveText('world')

    // Alt+F10 enters the toolbar, arrows move, Esc returns to the text.
    await page.keyboard.press('Alt+F10')
    await expect(toolbar.getByRole('button', { name: 'Bold' })).toBeFocused()
    await page.keyboard.press('ArrowRight')
    await expect(toolbar.getByRole('button', { name: 'Italic' })).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(editor).toBeFocused()

    // Typing collapses the selection: the toolbar goes away.
    await page.keyboard.press('ArrowRight')
    await page.keyboard.type('!')
    await expect(page.getByTestId('toolbar')).toHaveCount(0)
  })

  test('⌘⇧K and the toolbar add a URL link', async ({ page }) => {
    const editor = await openEditor(page)
    await focusEnd(page)
    await page.keyboard.type('see docs')
    for (let i = 0; i < 4; i++) await page.keyboard.press('Shift+ArrowLeft')
    await page.keyboard.press('ControlOrMeta+Shift+k')
    const field = page.getByRole('textbox', { name: 'Link address' })
    await expect(field).toBeFocused()
    await field.fill('javascript:alert(1)')
    await page.keyboard.press('Enter')
    await expect(page.getByText('Use an http, https, mailto or nucleus link.')).toBeVisible()
    await field.fill('https://example.com/docs')
    await page.keyboard.press('Enter')
    await expect(editor.locator('a')).toHaveAttribute('href', 'https://example.com/docs')
    await expect(editor.locator('a')).toHaveText('docs')
  })

  test('typing keeps the caret visible without a toolbar, handle or border', async ({ page }) => {
    const editor = await openEditor(page, doc(para('intro'), code('let a = 1'), para('end')))
    await focusEnd(page)
    await page.keyboard.type(' more words')
    await expect(page.getByTestId('toolbar')).toHaveCount(0)
    expect(await visibleHandles(page)).toBe(0)
    const style = await editor.evaluate((el) => {
      const s = getComputedStyle(el)
      return { outline: s.outlineStyle, marker: s.borderLeftStyle, shadow: s.boxShadow }
    })
    expect(style).toEqual({ outline: 'none', marker: 'none', shadow: 'none' })
    // The custom caret is shown and the native one hidden.
    await expect(page.getByTestId('caret')).toBeVisible()
    await expect(editor).toHaveAttribute('data-custom-caret')
  })

  test('text blocks never show a handle; a code block does on hover and focus', async ({ page }, info) => {
    const editor = await openEditor(page, doc(para('a text block'), code('let a = 1'), para('end')))
    if (!isPhone(info.project.name)) {
      await editor.locator('p').first().hover()
      await expect.poll(() => visibleHandles(page)).toBe(0)
      await editor.getByTestId('code-block').hover()
      await expect(editor.getByTestId('code-block').getByTestId('block-handle')).toBeVisible()
      await editor.locator('p').first().hover()
      await expect.poll(() => visibleHandles(page)).toBe(0)
    }
    expect(await editor.locator('p [data-testid="block-handle"], h1 [data-testid="block-handle"]').count()).toBe(0)
    await editor.locator('pre').click()
    await page.mouse.move(0, 0)
    await expect(editor.getByTestId('code-block').getByTestId('block-handle')).toBeVisible()
    await expect(editor.getByTestId('code-block').locator('[data-drag-handle]')).toHaveAttribute('draggable', 'true')
  })

  test('the block handle menu moves and deletes the block', async ({ page }) => {
    const editor = await openEditor(page, doc(para('first'), code('let a = 1'), para('last')))
    await editor.locator('pre').click()
    const grip = page.getByRole('button', { name: 'Code block actions' })
    await grip.click()
    const menu = page.getByRole('menu', { name: 'Code block actions' })
    await expect(menu.getByRole('menuitem')).toHaveText(['Move up', 'Move down', 'Delete'])
    await expect(menu.getByRole('menuitem').first()).toBeFocused()
    await page.keyboard.press('Enter')
    let saved = await savedDoc(page, (d) => d.content[0].type === 'codeBlock')
    expect(saved.content.map((n) => n.type)).toEqual(['codeBlock', 'paragraph', 'paragraph'])

    // Keyboard: Shift+F10 opens the menu of the block holding the caret.
    await editor.locator('pre').click()
    await page.keyboard.press('Shift+F10')
    await expect(page.getByRole('menu', { name: 'Code block actions' })).toBeVisible()
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Enter')
    saved = await savedDoc(page, (d) => !d.content.some((n) => n.type === 'codeBlock'))
    expect(saved.content.map(textOf)).toEqual(['first', 'last'])
  })

  test('Alt+↑/↓ move text blocks and list items', async ({ page }) => {
    const editor = await openEditor(
      page,
      doc(para('one'), para('two'), {
        type: 'bulletList',
        content: [
          { type: 'listItem', content: [para('a')] },
          { type: 'listItem', content: [para('b')] },
        ],
      }),
    )
    await editor.locator('p', { hasText: 'two' }).click()
    await page.keyboard.press('Alt+ArrowUp')
    await expect(editor.locator('> p')).toHaveText(['two', 'one'])
    await page.keyboard.type('!')
    await expect(editor.locator('> p').first()).toHaveText(/two/)
    await page.keyboard.press('Alt+ArrowDown')
    await expect(editor.locator('> p')).toHaveText(['one', /two/])
    await editor.locator('li', { hasText: 'b' }).click()
    await page.keyboard.press('Alt+ArrowUp')
    await expect(editor.locator('li')).toHaveText(['b', 'a'])
  })

  test('table rows and columns can be added, moved and removed', async ({ page }) => {
    test.slow()
    const cell = (type: string, text: string): Node => ({ type, content: [{ type: 'text', text }] })
    const row = (type: string, ...t: string[]): Node => ({ type: 'tableRow', content: t.map((x) => cell(type, x)) })
    const editor = await openEditor(
      page,
      doc({ type: 'table', content: [row('tableHeader', 'H1', 'H2'), row('tableCell', 'a1', 'a2'), row('tableCell', 'b1', 'b2')] }),
    )
    const table = editor.locator('table')
    await table.locator('td', { hasText: 'a1' }).click()
    const rowMenu = (n: number) => page.getByRole('button', { name: `Row ${n} actions` })
    const colMenu = (n: number) => page.getByRole('button', { name: `Column ${n} actions` })

    await rowMenu(2).click()
    await page.getByRole('menuitem', { name: 'Insert row below' }).click()
    await expect(table.locator('tr')).toHaveCount(4)
    await page.keyboard.type('new')
    await expect(table.locator('tr').nth(2).locator('td').first()).toHaveText('new')

    await rowMenu(3).click()
    await page.getByRole('menuitem', { name: 'Move row up' }).click()
    await expect(table.locator('tr').nth(1).locator('td').first()).toHaveText('new')

    await table.locator('td', { hasText: 'a1' }).click()
    await colMenu(1).click()
    await page.getByRole('menuitem', { name: 'Insert column right' }).click()
    await expect(table.locator('tr').first().locator('th')).toHaveCount(3)
    await colMenu(2).click()
    await page.getByRole('menuitem', { name: 'Move column left' }).click()
    await expect(table.locator('th').first()).toHaveText('')
    await colMenu(1).click()
    await page.getByRole('menuitem', { name: 'Delete column' }).click()
    await expect(table.locator('tr').first().locator('th')).toHaveCount(2)

    await table.locator('td', { hasText: 'b1' }).click()
    await rowMenu(4).click()
    await expect(page.getByRole('menuitem', { name: 'Move row down' })).toHaveAttribute('aria-disabled', 'true')
    await page.getByRole('menuitem', { name: 'Delete row' }).click()
    await expect(table.locator('tr')).toHaveCount(3)

    // The header row cannot be deleted or moved.
    await table.locator('th').first().click()
    await rowMenu(1).click()
    await expect(page.getByRole('menuitem', { name: 'Delete row' })).toHaveAttribute('aria-disabled', 'true')
    await page.keyboard.press('Escape')

    const saved = await savedDoc(page, (d) => d.content[0].content!.length === 3)
    const t = saved.content[0]
    expect(t.content!.map((r) => r.content!.map((c) => c.type))).toEqual([
      ['tableHeader', 'tableHeader'],
      ['tableCell', 'tableCell'],
      ['tableCell', 'tableCell'],
    ])
  })

  test('Tab moves between cells and Enter makes a line break inside a cell', async ({ page }) => {
    const editor = await openEditor(page)
    await focusEnd(page)
    await slash(page, 'table')
    await page.keyboard.type('a')
    await page.keyboard.press('Tab')
    await page.keyboard.type('b')
    await page.keyboard.press('Enter')
    await page.keyboard.type('c')
    const th = editor.locator('th')
    await expect(th.nth(0)).toHaveText('a')
    await expect(th.nth(1).locator('br')).toHaveCount(1)
    await expect(editor.locator('tr').first().locator('th')).toHaveCount(3)
  })

  test('toggle chevron opens with Enter or Space; check boxes toggle on click or Space', async ({ page }) => {
    const editor = await openEditor(
      page,
      doc(
        { type: 'toggle', content: [{ type: 'toggleSummary', content: [{ type: 'text', text: 'More' }] }, para('hidden body')] },
        { type: 'taskList', content: [{ type: 'taskItem', attrs: { checked: false }, content: [para('task')] }] },
      ),
    )
    const chevron = page.getByRole('button', { name: 'Toggle More' })
    await expect(chevron).toHaveAttribute('aria-expanded', 'false')
    await expect(editor.getByText('hidden body')).toBeHidden()
    await chevron.focus()
    await page.keyboard.press('Enter')
    await expect(chevron).toHaveAttribute('aria-expanded', 'true')
    await expect(editor.getByText('hidden body')).toBeVisible()
    await chevron.focus()
    await page.keyboard.press('Space')
    await expect(chevron).toHaveAttribute('aria-expanded', 'false')

    // Click and Space each toggle exactly once; focus stays on the box.
    const box = editor.getByRole('checkbox')
    await box.click()
    await expect(box).toBeChecked()
    await box.focus()
    await page.keyboard.press('Space')
    await expect(box).not.toBeChecked()
    await expect(box).toBeFocused()
    await page.keyboard.press('Space')
    await expect(box).toBeChecked()
    await expect(box).toBeFocused()
    const saved = await savedDoc(page, (d) => d.content[1].content![0].attrs!.checked === true)
    expect(saved.content[1].content![0].attrs!.checked).toBe(true)
  })

  test('under reduce motion the caret jumps and toggles open instantly', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' })
    const editor = await openEditor(
      page,
      doc({ type: 'toggle', content: [{ type: 'toggleSummary', content: [{ type: 'text', text: 'More' }] }, para('body')] }, para('text')),
    )
    await focusEnd(page)
    const caret = page.getByTestId('caret')
    await expect(caret).toBeVisible()
    expect(await caret.evaluate((el) => getComputedStyle(el).transitionDuration)).toMatch(/^0s(, 0s)*$/)
    await page.getByRole('button', { name: 'Toggle More' }).click()
    const body = editor.getByText('body')
    await expect(body).toBeVisible()
    expect(await body.evaluate((el) => getComputedStyle(el).animationName)).toBe('none')
  })

  test('the caret glides by default', async ({ page }) => {
    await openEditor(page, doc(para('text')))
    await focusEnd(page)
    await page.keyboard.type('a')
    const caret = page.getByTestId('caret')
    await expect(caret).toBeVisible()
    expect(await caret.evaluate((el) => getComputedStyle(el).transitionDuration)).not.toMatch(/^0s(, 0s)*$/)
  })

  test('split and pasted blocks get fresh, unique UUIDv7 ids', async ({ page }) => {
    skipIn(page, 'firefox', 'synthetic paste events carry no clipboardData in Firefox (test-tool limit)')
    const editor = await openEditor(page, doc(para('hello world')))
    await editor.locator('p').click()
    await page.keyboard.press('ControlOrMeta+End')
    for (let i = 0; i < 5; i++) await page.keyboard.press('ArrowLeft')
    await page.keyboard.press('Enter')
    await editor.evaluate((el) => {
      const dt = new DataTransfer()
      dt.setData('text/html', '<p>pasted one</p><p>pasted two</p>')
      dt.setData('text/plain', 'pasted one\n\npasted two')
      el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }))
    })
    await expect(editor.getByText('pasted two')).toBeVisible()
    const saved = await savedDoc(page, (d) => JSON.stringify(d).includes('pasted two'))
    // "hello " | "pasted one" | "pasted twoworld": the split and the pasted paragraph are new blocks.
    expect(saved.content.map(textOf)).toEqual(['hello ', 'pasted one', 'pasted twoworld'])
    const ids = blockIds(saved)
    expect(ids).toHaveLength(3)
    for (const id of ids) expect(id).toMatch(BLOCK_ID_RE)
    expect(new Set(ids).size).toBe(ids.length)
  })

  routedTest('a pasted YouTube link in an empty line becomes an embed', async ({ page }) => {
    skipIn(page, 'firefox', 'synthetic paste events carry no clipboardData in Firefox (test-tool limit)')
    const editor = await openEditor(page)
    await focusEnd(page)
    await editor.evaluate((el) => {
      const dt = new DataTransfer()
      dt.setData('text/plain', 'https://youtu.be/dQw4w9WgXcQ')
      el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }))
    })
    await expect(editor.getByTestId('video-block')).toBeVisible()
    await page.route('https://www.youtube-nocookie.com/**', (route) => route.fulfill({ contentType: 'text/html', body: '' }))
    await activate(page.getByRole('button', { name: 'Play YouTube video' }))
    await expect(editor.getByTestId('video-block').locator('iframe')).toHaveAttribute('src', /embed\/dQw4w9WgXcQ\?autoplay=1$/)
  })

  test('Alt+↑/↓ with the caret in a table cell move the whole table', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))
    const cell = (type: string, text: string): Node => ({ type, content: [{ type: 'text', text }] })
    const table: Node = {
      type: 'table',
      content: [
        { type: 'tableRow', content: [cell('tableHeader', 'H')] },
        { type: 'tableRow', content: [cell('tableCell', 'c')] },
      ],
    }
    const editor = await openEditor(page, doc(para('above'), table, para('below')))
    await editor.locator('td', { hasText: 'c' }).click()
    await page.keyboard.press('Alt+ArrowUp')
    let saved = await savedDoc(page, (d) => d.content[0].type === 'table')
    expect(saved.content.map((n) => n.type)).toEqual(['table', 'paragraph', 'paragraph'])
    // Already first: nothing moves and nothing throws.
    await page.keyboard.press('Alt+ArrowUp')
    await page.keyboard.press('Alt+ArrowDown')
    await page.keyboard.press('Alt+ArrowDown')
    saved = await savedDoc(page, (d) => d.content[2]?.type === 'table')
    expect(saved.content.map(textOf)).toEqual(['above', 'below', 'Hc'])
    await expect(editor.locator('td')).toHaveText('c')
    expect(errors).toEqual([])
  })

  test('dragging a block by its grip keeps its id', async ({ page }, info) => {
    test.skip(isPhone(info.project.name), 'drag is a pointer gesture; phone uses the menu')
    const codeId = '019a0000-0000-7000-8000-0000000000c1'
    const editor = await openEditor(
      page,
      doc(para('one'), { ...code('let a = 1'), attrs: { id: codeId, language: '' } }, para('two'), para('three')),
    )
    await editor.getByTestId('code-block').hover()
    const grip = page.getByRole('button', { name: 'Code block actions' })
    // Dropped at the start of "three": the code block lands between "two" and "three".
    await grip.dragTo(editor.locator('p', { hasText: 'three' }), { targetPosition: { x: 2, y: 4 } })
    const saved = await savedDoc(page, (d) => d.content[2]?.type === 'codeBlock')
    expect(saved.content.map((n) => n.type)).toEqual(['paragraph', 'paragraph', 'codeBlock', 'paragraph'])
    expect(saved.content[2].attrs!.id).toBe(codeId)
    expect(new Set(blockIds(saved)).size).toBe(blockIds(saved).length)
  })

  test('a video link pasted into a list item or after text stays a link', async ({ page }) => {
    skipIn(page, 'firefox', 'synthetic paste events carry no clipboardData in Firefox (test-tool limit)')
    const url = 'https://youtu.be/dQw4w9WgXcQ'
    const paste = (text: string) =>
      page.getByTestId('editor').evaluate((el, t) => {
        const dt = new DataTransfer()
        dt.setData('text/plain', t)
        el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }))
      }, text)
    // Stored trees are canonical (no trailing space), so the space is typed.
    const editor = await openEditor(page, doc(para('watch'), { type: 'bulletList', content: [{ type: 'listItem', content: [{ type: 'paragraph' }] }] }))
    await editor.locator('p').first().click()
    await page.keyboard.press('End')
    await page.keyboard.type(' ')
    await paste(url)
    await expect(editor.locator('p').first()).toHaveText(`watch ${url}`)
    await expect(editor.locator('p').first().locator('a')).toHaveAttribute('href', url)

    await editor.locator('li p').click()
    await paste(url)
    await expect(editor.locator('li a')).toHaveAttribute('href', url)
    await expect(editor.getByTestId('video-block')).toHaveCount(0)
    const saved = await savedDoc(page, (d) => JSON.stringify(d.content[1]).includes('youtu.be'))
    expect(saved.content[1].content![0].content![0].type).toBe('paragraph')
  })

  test('the editor content survives a reload (saved to the server)', async ({ page }) => {
    const editor = await openEditor(page)
    await focusEnd(page)
    await page.keyboard.type('kept here')
    await savedDoc(page, (d) => JSON.stringify(d).includes('kept here'))
    await page.reload()
    await expect(editor).toContainText('kept here')
  })

  test('phone: the slash menu and toolbar work by touch, with no horizontal scroll', async ({ page }, info) => {
    test.skip(!isPhone(info.project.name), 'phone layout only')
    const editor = await openEditor(page, SAMPLE_DOC)
    await expect(editor.locator('table')).toBeVisible()
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(overflow).toBeLessThanOrEqual(0)

    await editor.locator('p').last().tap()
    await page.keyboard.type('/')
    const item = page.getByRole('option', { name: /Quote/ })
    await expect(item).toBeVisible()
    expect((await item.boundingBox())!.height).toBeGreaterThanOrEqual(44)
    await item.tap()
    await expect(editor.locator('blockquote')).toHaveCount(2)
    await page.keyboard.type('touch words')
    for (let i = 0; i < 5; i++) await page.keyboard.press('Shift+ArrowLeft')
    const bold = page.getByRole('toolbar').getByRole('button', { name: 'Bold' })
    await expect(bold).toBeVisible()
    expect((await bold.boundingBox())!.height).toBeGreaterThanOrEqual(44)
    await bold.tap()
    await expect(editor.locator('blockquote strong')).toHaveText('words')
    const after = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(after).toBeLessThanOrEqual(0)
  })
})
