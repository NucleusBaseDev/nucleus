import { activate } from './test.ts'
import { focusLine } from './focus-helpers.ts'
import { ROOT_PASSWORD, expect, signInForm, routedTest, test } from './fresh-server.ts'

// Story 5 acceptance: install and sign-in. Every test runs on its own fresh
// server (first start or env root password), in the desktop and phone-touch
// projects.

test.describe('first start', () => {
  test('setup → wizard → home: root ends signed in on /o/<orgId> with one workspace and a KB Home', async ({ page, fresh }) => {
    await page.emulateMedia({ colorScheme: 'light' })
    // Every route goes to root setup until root exists.
    await page.goto(fresh.baseURL + '/o/x/page/y')
    await expect(page).toHaveURL(/\/setup$/)
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
    // While setup is required, the API answers unavailable.
    const gated = await page.request.get(fresh.baseURL + '/api/v1/orgs')
    expect(gated.status()).toBe(503)
    expect((await gated.json()).code).toBe('unavailable')

    await expect(page.getByRole('heading', { name: 'Set up the root account' })).toBeVisible()
    await page.getByLabel('Setup token').fill('0'.repeat(64))
    await page.getByLabel('Password', { exact: true }).fill(ROOT_PASSWORD)
    await page.getByLabel('Confirm password').fill(ROOT_PASSWORD)
    await activate(page.getByRole('button', { name: 'Create root account' }))
    await expect(page.getByTestId('auth-error')).toHaveText("That setup token isn't valid. Check the server log for the current one.")
    await expect(page.getByLabel('Setup token')).toBeFocused()
    await expect(page.getByLabel('Password', { exact: true })).toHaveValue('')

    // Mismatch is handled in the browser.
    await page.getByLabel('Setup token').fill(fresh.token!)
    await page.getByLabel('Password', { exact: true }).fill(ROOT_PASSWORD)
    await page.getByLabel('Confirm password').fill(ROOT_PASSWORD + 'x')
    await page.keyboard.press('Enter')
    await expect(page.getByTestId('auth-error')).toHaveText("The passwords don't match.")

    await page.getByLabel('Password', { exact: true }).fill(ROOT_PASSWORD)
    await page.getByLabel('Confirm password').fill(ROOT_PASSWORD)
    await activate(page.getByRole('button', { name: 'Create root account' }))

    // Step change: the branded loader in the box, then step 2 with focus on its heading.
    await expect(page.getByTestId('branded-loader')).toBeVisible()
    const loaderLockup = page.getByTestId('branded-loader').getByTestId('logo-mark')
    await expect(loaderLockup).toHaveAttribute('aria-hidden', 'true')
    await expect(loaderLockup.getByTestId('wordmark').locator('> path')).toHaveCount(7)
    await expect(loaderLockup.locator('text')).toHaveCount(0)
    expect(await loaderLockup.evaluate((svg) => {
      const outer = svg.getBoundingClientRect()
      const wordmark = svg.querySelector('[data-testid="wordmark"]')!.getBoundingClientRect()
      return wordmark.width > 0 && wordmark.height > 0 && wordmark.left >= outer.left - 1 && wordmark.right <= outer.right + 1 && wordmark.top >= outer.top - 1 && wordmark.bottom <= outer.bottom + 1
    })).toBe(true)
    await expect(loaderLockup.getByTestId('logo-core')).toHaveCSS('animation-name', /branded-loader-core/)
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await expect(loaderLockup.getByTestId('logo-core')).toHaveCSS('animation-name', 'none')
    await page.emulateMedia({ reducedMotion: 'no-preference' })
    const orgHeading = page.getByRole('heading', { name: 'Name your first organization' })
    await expect(orgHeading).toBeFocused()
    await expect(page.locator('[aria-current="step"]')).toContainText('Organization')

    // An empty name is refused in place.
    // Continue stays focusable with aria-disabled until the name is valid.
    await expect(page.getByRole('button', { name: 'Continue' })).toHaveAttribute('aria-disabled', 'true')
    await page.getByLabel('Organization name').press('Enter')
    await expect(page.getByTestId('auth-error')).toHaveText('Give your organization a name.')
    await page.getByLabel('Organization name').fill("Vipin's space")
    await activate(page.getByRole('button', { name: 'Continue' }))

    await expect(page.getByRole('heading', { name: 'Just you, or a team?' })).toBeFocused()
    await expect(page.getByText("Step 3 of 3 · Vipin's space")).toBeVisible()
    await activate(page.getByRole('radio', { name: /^A team/ }))
    await activate(page.getByRole('button', { name: 'Open Nucleus' }))

    await expect(page).toHaveURL(new RegExp(`${fresh.baseURL}/o/[0-9a-f-]{36}$`))
    // The new workspace opens Today; its KB and Home still exist.
    await expect(page.getByRole('heading', { name: 'Today', exact: true })).toBeFocused()
    await expect(page.getByRole('heading', { name: 'All clear.' })).toBeVisible()

    const orgId = new URL(page.url()).pathname.split('/')[2]
    const org = await (await page.request.get(`${fresh.baseURL}/api/v1/orgs/${orgId}`)).json()
    expect(org.mode).toBe('team')
    expect(org.workspaces).toHaveLength(1)
    expect(org.workspaces[0]).toMatchObject({ name: "Vipin's space", kbEnabled: true })
    expect(org.workspaces[0].homeFolderId).toMatch(/^[0-9a-f-]{36}$/)
    await page.goto(`${fresh.baseURL}/o/${orgId}/w/${org.workspaces[0].id}`)
    await expect(page.getByRole('heading', { name: 'Home is empty' })).toBeVisible()
    await expect(page.getByTestId('kb-empty').getByRole('button', { name: 'New page' })).toBeVisible()

    // The token works once.
    const reuse = await page.request.post(fresh.baseURL + '/api/v1/cmd/org.SetupRoot', {
      data: { commandId: '0198c9a0-0000-7000-8000-0000000000aa', payload: { token: fresh.token, password: ROOT_PASSWORD } },
    })
    expect((await reuse.json()).details.reason).toBe('token_used')

    // Acceptance: neither the password nor a raw session id is in instance.db.
    const cookie = (await page.context().cookies(fresh.baseURL)).find((c) => c.name === 'nucleus_session')!
    expect(cookie.httpOnly).toBe(true)
    expect(cookie.sameSite).toBe('Lax')
    const db = fresh.instanceBytes()
    expect(db.includes(ROOT_PASSWORD)).toBe(false)
    expect(db.includes(cookie.value)).toBe(false)
    expect(db.includes(fresh.token!)).toBe(false)
  })

  test('skip org → no-org state → create organization (dark)', async ({ page, fresh }) => {
    await page.emulateMedia({ colorScheme: 'dark' })
    await page.goto(fresh.baseURL + '/')
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
    await page.getByLabel('Setup token').fill(fresh.token!)
    await page.getByLabel('Password', { exact: true }).fill(ROOT_PASSWORD)
    await page.getByLabel('Confirm password').fill(ROOT_PASSWORD)
    await activate(page.getByRole('button', { name: 'Create root account' }))
    await expect(page.getByRole('heading', { name: 'Name your first organization' })).toBeFocused()

    await activate(page.getByRole('button', { name: 'Skip for now' }))
    await expect(page).toHaveURL(fresh.baseURL + '/')
    await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeFocused()
    await expect(page.getByTestId('account-name')).toHaveText('@root')

    await activate(page.getByRole('link', { name: 'Create organization' }))
    await expect(page).toHaveURL(/\/new-org$/)
    await expect(page.getByRole('button', { name: 'Skip for now' })).toHaveCount(0)
    await page.getByLabel('Organization name').fill('Build')
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { name: 'Just you, or a team?' })).toBeFocused()
    // The focus line follows the whole choice card.
    await page.keyboard.press('Tab')
    const choice = page.locator('[data-testid="wizard-choice"]:has(input:focus)')
    await expect(choice).toHaveCount(1)
    await focusLine(choice)
    await page.keyboard.press('Enter') // "Just me" is chosen; Enter continues
    await expect(page.getByRole('heading', { name: 'Today', exact: true })).toBeFocused()
    await expect(page.getByRole('heading', { name: 'All clear.' })).toBeVisible()

    // A second org with the same name, any case, is refused.
    await page.goto(fresh.baseURL + '/new-org')
    await page.getByLabel('Organization name').fill('BUILD')
    await activate(page.getByRole('button', { name: 'Continue' }))
    await expect(page.getByTestId('auth-error')).toHaveText('An organization with that name already exists.')
  })
})

test.describe('sign-in', () => {
  for (const scheme of ['light', 'dark'] as const) {
    routedTest(`sign-in → landing → sign-out → sign-in (${scheme})`, { tag: '@key-flow' }, async ({ page, freshRoot }) => {
      await page.emulateMedia({ colorScheme: scheme })
      // No token is printed when NUCLEUS_ROOT_PASSWORD is set.
      expect(freshRoot.token).toBeUndefined()
      await page.goto(freshRoot.baseURL + '/')
      await expect(page).toHaveURL(/\/login$/)
      await expect(page.locator('html')).toHaveAttribute('data-theme', scheme)
      const loginLockup = page.getByTestId('login-lockup').locator('> svg')
      await expect(loginLockup).toHaveCount(1)
      await expect(loginLockup).toHaveAttribute('aria-label', 'Nucleus')
      await expect(loginLockup.getByTestId('logo-n')).toHaveCount(1)
      await expect(loginLockup.getByTestId('wordmark').locator('> path')).toHaveCount(7)
      await expect(loginLockup.locator('text')).toHaveCount(0)
      if (await loginLockup.isVisible()) {
        expect(await loginLockup.evaluate((svg) => {
          const outer = svg.getBoundingClientRect()
          const wordmark = svg.querySelector('[data-testid="wordmark"]')!.getBoundingClientRect()
          return wordmark.width > 0 && wordmark.height > 0 && wordmark.left >= outer.left - 1 && wordmark.right <= outer.right + 1 && wordmark.top >= outer.top - 1 && wordmark.bottom <= outer.bottom + 1
        })).toBe(true)
      }
      await expect(page.getByRole('heading', { name: 'Welcome back' })).toBeVisible()
      await expect(page.getByText('Sign in to continue')).toBeVisible()
      const viewport = page.viewportSize()
      if (viewport && viewport.width >= 1000) {
        for (const width of [1000, 1440, 1920]) {
          await page.setViewportSize({ width, height: 900 })
          const plan = await page.getByTestId('login-step').locator('b').first().boundingBox()
          const know = await page.getByTestId('login-step').locator('b').last().boundingBox()
          const wordmark = await page.getByTestId('login-giant').locator('svg g').boundingBox()
          expect(Math.abs(wordmark!.x - plan!.x)).toBeLessThan(2)
          expect(Math.abs(wordmark!.x + wordmark!.width - know!.x - know!.width)).toBeLessThan(2)
        }
        await page.setViewportSize(viewport)
      }
      await expect(page.getByRole('radiogroup', { name: 'Theme' })).toBeVisible()

      let release!: () => void
      const held = new Promise<void>((resolve) => { release = resolve })
      await page.route('**/api/v1/cmd/org.SignIn', async (route) => {
        await held
        await route.continue()
      }, { times: 1 })
      try {
        await signInForm(page)
        await expect(page.getByRole('button', { name: 'Signing in…' })).toHaveAttribute('aria-busy', 'true')
      } finally {
        release()
      }
      // The whole screen fades into the branded loader, then the landing screen.
      await expect(page.getByTestId('signin-overlay')).toBeVisible()
      await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeFocused({ timeout: 10_000 })

      await activate(page.getByRole('button', { name: 'Sign out' }))
      await expect(page).toHaveURL(/\/login$/)
      const after = await page.request.get(freshRoot.baseURL + '/api/v1/orgs')
      expect(after.status()).toBe(401)

      await signInForm(page)
      await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
    })
  }

  test('the theme switch applies at once', async ({ page, freshRoot }) => {
    await page.emulateMedia({ colorScheme: 'light' })
    await page.goto(freshRoot.baseURL + '/login')
    await activate(page.getByRole('radio', { name: 'Dark' }))
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
    await expect(page.getByRole('radio', { name: 'Dark' })).toHaveAttribute('aria-checked', 'true')
    await activate(page.getByRole('radio', { name: 'Light' }))
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  })

  routedTest('wrong password: inline error, password cleared, username kept', async ({ page, freshRoot }) => {
    await page.goto(freshRoot.baseURL + '/login')
    let release!: () => void
    const held = new Promise<void>((resolve) => { release = resolve })
    let requests = 0
    await page.route('**/api/v1/cmd/org.SignIn', async (route) => {
      requests++
      await held
      await route.continue()
    })
    await page.getByLabel('Username').fill('root')
    const password = page.getByLabel('Password', { exact: true })
    await password.fill('wrong password!')
    try {
      await password.press('Enter')
      const busy = page.getByRole('button', { name: 'Signing in…' })
      await expect(busy).toBeVisible()
      await expect(busy).toHaveAttribute('aria-busy', 'true')
      await expect(busy).toHaveAttribute('aria-disabled', 'true')
      await password.press('Enter')
      await busy.click({ force: true })
      await expect(page.getByTestId('branded-loader')).toHaveCount(0)
      await expect.poll(() => requests).toBe(1)
    } finally {
      release()
    }
    await expect(page.getByTestId('auth-error')).toHaveText("That username and password don't match.")
    await expect(page.getByLabel('Password', { exact: true })).toHaveValue('')
    await expect(page.getByLabel('Password', { exact: true })).toBeFocused()
    await expect(page.getByLabel('Username')).toHaveValue('root')
    await expect(page.getByTestId('branded-loader')).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Sign in to Nucleus' })).toBeEnabled()
    expect(requests).toBe(1)
    // The reveal toggle is a pressed-state button.
    const reveal = page.getByRole('button', { name: 'Show password' })
    await expect(reveal).toHaveAttribute('aria-pressed', 'false')
    await activate(reveal)
    await expect(reveal).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByLabel('Password', { exact: true })).toHaveAttribute('type', 'text')
  })

  test('rate limit: the sixth attempt locks the form with a countdown', async ({ page, freshRoot }) => {
    await page.goto(freshRoot.baseURL + '/login')
    for (let i = 0; i < 5; i++) {
      const answered = page.waitForResponse((r) => r.url().endsWith('/api/v1/cmd/org.SignIn'))
      await signInForm(page, 'wrong password!')
      expect((await answered).status()).toBe(401)
    }
    await signInForm(page)
    await expect(page.getByTestId('auth-error')).toHaveText('Too many attempts. Try again in 15 min.')
    const button = page.getByRole('button', { name: 'Sign in to Nucleus' })
    await expect(button).toHaveAttribute('aria-disabled', 'true')
    await expect(button).toHaveAttribute('aria-describedby', 'login-message')
    // Still locked: the form stays on the login.
    await page.getByLabel('Password', { exact: true }).fill(ROOT_PASSWORD)
    await button.click({ force: true })
    await expect(page).toHaveURL(/\/login$/)
  })

  test('commands need the session and its CSRF token', async ({ page, freshRoot }) => {
    const cmd = (headers?: Record<string, string>) =>
      page.request.post(freshRoot.baseURL + '/api/v1/cmd/org.CreateOrg', {
        headers,
        data: { commandId: '0198c9a0-0000-7000-8000-0000000000bb', payload: { orgId: '0198c9a0-0000-7000-8000-0000000000cc', name: 'X' } },
      })
    expect((await cmd()).status()).toBe(401)
    await page.goto(freshRoot.baseURL + '/login')
    await signInForm(page)
    await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
    expect((await cmd()).status()).toBe(403)
    expect((await cmd({ 'X-CSRF-Token': 'wrong' })).status()).toBe(403)
    const orgs = await (await page.request.get(freshRoot.baseURL + '/api/v1/orgs')).json()
    expect(orgs.orgs).toEqual([])
  })
})
