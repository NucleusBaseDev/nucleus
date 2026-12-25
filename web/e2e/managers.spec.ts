import { expect, ROOT_PASSWORD, test } from './fresh-server.ts'
import { chromiumOnly } from './test.ts'

// FEN-28 and FEN-29: whatever a password manager draws on a sign-in field is
// hidden, during and after sign-in, while it can still fill and offer a list.
// The managers here are stand-ins that add what real ones add.

// The stand-ins style their own elements, which a real extension may do whatever the page's policy.
test.use({ bypassCSP: true })

test('icons are hidden however they are drawn; filling and a pick list keep working', async ({ page, freshRoot }) => {
  await page.goto(freshRoot.baseURL + '/login')
  await expect(page.getByLabel('Username')).toBeVisible()
  await page.evaluate(() => {
    const [username, password] = [...document.querySelectorAll<HTMLInputElement>('[data-auth-input] input')]
    const make = (name: string, style: Partial<CSSStyleDeclaration>, tag = 'div') => {
      const el = document.createElement(tag)
      el.dataset.manager = name
      el.textContent = '***'
      Object.assign(el.style, style)
      return el
    }
    const over = (input: Element, from: number) => {
      const r = input.getBoundingClientRect()
      return { position: 'fixed', top: `${r.top + r.height / 2 - 12}px`, left: `${r.right - from}px`, width: '24px', height: '24px', zIndex: '2147483646', background: 'yellow', overflow: 'hidden' }
    }
    // Beside the input, as Norton does.
    const norton = make('beside', over(username, 64))
    norton.id = 'password-manager-field-styling-divId-abc'
    username.insertAdjacentElement('afterend', norton)
    // Floating over the field, from the end of the page.
    document.body.append(make('floating', over(password, 26)))
    // Inside a shadow tree of its own, added outside the body.
    const host = document.createElement('acme-vault')
    host.dataset.manager = 'shadow'
    host.attachShadow({ mode: 'closed' }).append(make('inner', over(username, 28)))
    document.documentElement.append(host)
    // A button put inside the field, and a field painted as filled.
    username.parentElement!.append(make('button', {}, 'button'))
    Object.assign(password.style, { background: 'yellow', backgroundImage: 'linear-gradient(red, red)', boxShadow: '0 0 0 4px yellow' })
    // A list to pick from, under the username field.
    const r = username.getBoundingClientRect()
    document.body.append(make('list', { position: 'fixed', top: `${r.bottom + 4}px`, left: `${r.left}px`, width: `${r.width}px`, height: '140px', zIndex: '2147483646', background: 'white' }))
  })

  const icons = page.locator('[data-manager="beside"], [data-manager="floating"], [data-manager="shadow"], [data-manager="button"]')
  await expect(icons).toHaveCount(4)
  await expect.poll(() => icons.evaluateAll((els) => els.filter((el) => (el as HTMLElement).checkVisibility()).length)).toBe(0)
  await expect(page.locator('[data-manager="list"]')).toBeVisible()
  const painted = await page.getByLabel('Password', { exact: true }).evaluate((el) => {
    const s = getComputedStyle(el)
    return [s.backgroundColor, s.backgroundImage, s.boxShadow]
  })
  expect(painted).toEqual(['rgba(0, 0, 0, 0)', 'none', 'none'])
  // A manager that keeps its icon and its list in one element gets the list back when it opens it.
  await page.getByLabel('Username').evaluate((input) => {
    const r = input.getBoundingClientRect()
    const host = document.createElement('acme-single')
    host.dataset.manager = 'single'
    const icon = document.createElement('div')
    Object.assign(icon.style, { position: 'fixed', top: `${r.top + 12}px`, left: `${r.right - 100}px`, width: '96px', height: '20px', zIndex: '2147483646' })
    icon.textContent = '*'
    host.append(icon)
    document.body.append(host)
  })
  const single = page.locator('[data-manager="single"]')
  await expect(single).toHaveAttribute('data-field-overlay', '')
  await single.evaluate((host) => {
    const list = (host.firstElementChild as HTMLElement).cloneNode() as HTMLElement
    const r = document.querySelector('[data-auth-input] input')!.getBoundingClientRect()
    Object.assign(list.style, { top: `${r.bottom + 4}px`, left: `${r.left}px`, width: `${r.width}px`, height: '80px', background: 'white' })
    list.dataset.list = ''
    host.append(list)
  })
  await expect(single.locator('[data-list]')).toBeVisible()
  await expect(single).not.toHaveAttribute('data-field-overlay', '')
  await single.locator('[data-list]').evaluate((el) => el.remove())
  await expect(single).toHaveAttribute('data-field-overlay', '')
  await single.evaluate((el) => el.remove())

  // A manager that puts a wrapper of its own around a field: the field stays, its badge in there goes.
  await page.getByLabel('Username').evaluate((input) => {
    const wrap = document.createElement('acme-wrap')
    input.replaceWith(wrap)
    wrap.append(input)
    const r = input.getBoundingClientRect()
    const badge = document.createElement('div')
    badge.dataset.manager = 'wrapped'
    Object.assign(badge.style, { position: 'fixed', top: `${r.top + 12}px`, left: `${r.right - 120}px`, width: '110px', height: '20px', zIndex: '2147483646' })
    badge.textContent = '*'
    wrap.append(badge)
  })
  await expect(page.locator('[data-manager="wrapped"]')).toBeHidden()
  await expect(page.getByLabel('Username')).toBeVisible()
  await page.getByLabel('Username').evaluate((input) => input.parentElement!.replaceWith(input))
  // One that draws into its own shadow tree only after its host is in place: nothing in the page changes.
  await page.getByLabel('Username').evaluate((input) => {
    const host = document.createElement('acme-late')
    host.dataset.manager = 'late-shadow'
    const root = host.attachShadow({ mode: 'closed' })
    document.documentElement.append(host)
    setTimeout(() => {
      const r = input.getBoundingClientRect()
      const icon = document.createElement('div')
      Object.assign(icon.style, { position: 'fixed', top: `${r.top + 10}px`, left: `${r.right - 30}px`, width: '24px', height: '24px', zIndex: '2147483646' })
      icon.textContent = '*'
      root.append(icon)
    }, 900)
  })
  await expect(page.locator('[data-manager="late-shadow"]')).toHaveAttribute('data-field-overlay', '')
  // A list opened under one field may lie over the end of the next: it is still a list.
  await page.getByLabel('Username').evaluate((input) => {
    const [from, over] = [input.getBoundingClientRect(), document.querySelectorAll('[data-auth-input] input')[1].getBoundingClientRect()]
    const list = document.createElement('div')
    list.dataset.manager = 'over-next'
    Object.assign(list.style, { position: 'fixed', top: `${from.bottom + 4}px`, left: `${over.right - 140}px`, width: '140px', height: `${over.bottom - from.bottom - 8}px`, zIndex: '2147483646', background: 'white' })
    document.body.append(list)
  })
  const overNext = page.locator('[data-manager="over-next"]')
  // Past two of the watch's rounds.
  await page.waitForTimeout(900)
  await expect(overNext).toBeVisible()
  await overNext.evaluate((el) => el.remove())
  // Nothing of the app's own is ever marked: only what the stand-ins added.
  expect(await page.locator('[data-field-overlay]:not([data-manager])').count()).toBe(0)

  // Filled by the browser: no fill color of its own.
  chromiumOnly(page, 'computed styles through CDP')
  const cdp = await page.context().newCDPSession(page)
  await cdp.send('DOM.enable')
  await cdp.send('CSS.enable')
  const { root } = await cdp.send('DOM.getDocument', { depth: -1 })
  const { nodeIds } = await cdp.send('DOM.querySelectorAll', { nodeId: root.nodeId, selector: '[data-auth-input] input' })
  const username = page.getByLabel('Username')
  for (const scheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: scheme })
    await expect(page.locator('html')).toHaveAttribute('data-theme', scheme)
    const typed = await username.evaluate((el) => getComputedStyle(el).color)
    for (const nodeId of nodeIds) await cdp.send('CSS.forcePseudoState', { nodeId, forcedPseudoClasses: ['autofill'] })
    expect(await username.evaluate((el) => el.matches(':autofill'))).toBe(true)
    await page.waitForTimeout(300)
    expect(
      await username.evaluate((el) => {
        const s = getComputedStyle(el)
        return [s.backgroundColor, s.getPropertyValue('-webkit-text-fill-color'), s.caretColor]
      }),
    ).toEqual(['rgba(0, 0, 0, 0)', typed, typed])
    for (const nodeId of nodeIds) await cdp.send('CSS.forcePseudoState', { nodeId, forcedPseudoClasses: [] })
  }
  // The app's own button stays.
  await expect(page.getByRole('button', { name: 'Show password' })).toBeVisible()

  // Filling as a manager does: the value set, then announced.
  await page.evaluate((secret) => {
    document.querySelector('[data-manager="list"]')!.remove()
    const [username, password] = [...document.querySelectorAll<HTMLInputElement>('[data-auth-input] input')]
    const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!
    for (const [input, value] of [[username, 'root'], [password, secret]] as const) {
      set.call(input, value)
      input.dispatchEvent(new Event('input', { bubbles: true }))
    }
  }, ROOT_PASSWORD)
  // The transition can finish before Playwright's next assertion, especially
  // on phone emulation. Record the icons while the overlay is actually mounted.
  await page.evaluate(() => {
    const observer = new MutationObserver(() => {
      if (!document.querySelector('[data-testid="signin-overlay"]')) return
      const icons = document.querySelectorAll<HTMLElement>('[data-manager="beside"], [data-manager="floating"], [data-manager="shadow"], [data-manager="button"]')
      ;(window as unknown as { managerOverlayCheck?: number }).managerOverlayCheck = [...icons].filter((el) => el.checkVisibility()).length
      observer.disconnect()
    })
    observer.observe(document.documentElement, { childList: true, subtree: true })
  })
  await page.getByRole('button', { name: 'Sign in to Nucleus' }).click()
  await expect.poll(() => page.evaluate(() => (window as unknown as { managerOverlayCheck?: number }).managerOverlayCheck), { timeout: 10_000 }).toBe(0)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  // What was added outside the form is still in the document, and still hidden.
  const left = page.locator('[data-manager="floating"], [data-manager="shadow"]')
  await expect(left).toHaveCount(2)
  for (const el of await left.all()) await expect(el).toBeHidden()
})

test('the setup fields are kept clear too, including an icon that arrives late', async ({ page, fresh }) => {
  await page.goto(fresh.baseURL + '/setup')
  const password = page.getByLabel('Password', { exact: true })
  await expect(password).toBeVisible()
  await password.evaluate((input) => {
    setTimeout(() => {
      const r = input.getBoundingClientRect()
      const el = document.createElement('div')
      el.dataset.manager = 'late'
      Object.assign(el.style, { position: 'fixed', top: `${r.top + 8}px`, left: `${r.right - 30}px`, width: '24px', height: '24px', zIndex: '99999' })
      el.textContent = '*'
      document.body.append(el)
    }, 700)
  })
  await expect(page.locator('[data-manager="late"]')).toHaveCount(1)
  await expect(page.locator('[data-manager="late"]')).toBeHidden()
  await expect(page.getByLabel('Setup token')).toBeEditable()
})
