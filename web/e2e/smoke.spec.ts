import { expect, test } from './test.ts'
import { openRail } from './kb-helpers.ts'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { createHash } from 'node:crypto'

// Independent fingerprints of N, U, C, L, E, U, S from Inter Display Black
// 4.001, verified against the source font. Do not derive these from the app.
const NUCLEUS_GLYPHS = [
  '596c4a8a4cc5a7bf6f950211cfe6bba202bb9219d28b0d90c2cbd2866956e8a1',
  'd96784fd6dd7885df2e386e57d8abb8b7f3ae225addbd6d23ff98a35b9cc5452',
  '3e73871521ab01a7ac646a0b145d7451bb65d7fee27942c147ce50e08e84440b',
  '5cdf474be77754135aff94c16deab1f0f98f6fe7fc4e5f231001580cf0640ad6',
  'f45c9414d79ba35a25e832c3bc5b3363b9a2e914a78224475153498b21bb4ff7',
  'd96784fd6dd7885df2e386e57d8abb8b7f3ae225addbd6d23ff98a35b9cc5452',
  '7da6aa3a3e09e44be3e9f8e245ac0e942ca2fc0a22a6b6fe5cb2497af3869253',
]
const fingerprint = (value: string) => createHash('sha256').update(value).digest('hex')

function contrast(foreground: string, background: string) {
  const luminance = (color: string) => {
    const parts = color.match(/[\d.]+/g)
    if (!parts || parts.length < 3) throw new Error(`Expected computed RGB color, got ${color}`)
    const linear = parts.slice(0, 3).map((part) => {
      const c = Number(part) / 255
      return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
    })
    return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2]
  }
  const a = luminance(foreground), b = luminance(background)
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
}

// A gradient's computed backgroundColor is transparent. Test its opaque stops
// and the extremes of each translucent glow, rather than treating it as black.
function backgroundSamples(color: string, image: string): string[] {
  if (image === 'none') return [color]
  const colors = [...image.matchAll(/rgba?\([^)]*\)/g)].map(([value]) => {
    const parts = value.match(/[\d.]+/g)!.map(Number)
    return { rgb: parts.slice(0, 3), alpha: parts[3] ?? 1 }
  })
  let samples = colors.filter((item) => item.alpha === 1).map((item) => item.rgb)
  if (!samples.length) throw new Error(`Gradient has no opaque color stop: ${image}`)
  for (const overlay of colors.filter((item) => item.alpha > 0 && item.alpha < 1)) {
    samples = samples.flatMap((base) => [base, base.map((channel, i) => channel * (1 - overlay.alpha) + overlay.rgb[i] * overlay.alpha)])
  }
  return samples.map((rgb) => `rgb(${rgb.join(', ')})`)
}

test('healthz answers ok', async ({ request }) => {
  const res = await request.get('/healthz')
  expect(res.status()).toBe(200)
  expect(await res.json()).toEqual({ status: 'ok' })
})

// The shared server's root is signed in and owns the "E2E" organization
// (global-setup.ts).
test('the embedded app loads and reaches the server', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveURL(/\/o\/[0-9a-f-]{36}/)
  const rail = await openRail(page)
  await expect(rail.getByTestId('context-org')).toHaveText('E2E')
  await expect(rail.getByRole('button', { name: 'root (@root), account menu' })).toBeVisible()
})

test('deep links into an unknown organization say not found', async ({ page }) => {
  await page.goto('/o/x/page/y')
  await expect(page.getByTestId('not-found')).toBeVisible()
  await expect(await openRail(page)).toBeVisible()
})

test('unknown API routes return AD-18 not_found', async ({ request }) => {
  const res = await request.get('/api/v1/does-not-exist')
  expect(res.status()).toBe(404)
  expect(await res.json()).toMatchObject({ code: 'not_found' })
})

test('the app makes no external requests', async ({ page, baseURL }) => {
  const external: string[] = []
  page.on('request', (req) => {
    if (!req.url().startsWith(baseURL!) && !req.url().startsWith('data:')) external.push(req.url())
  })
  await page.goto('/')
  await expect(page.locator('main')).toBeVisible()
  await openRail(page)
  expect(external).toEqual([])
})

test.describe('design foundation', () => {
  // Chromium reports "no preference" as light (the CSS spec dropped
  // no-preference), so the dark fallback is covered by theme.test.ts.
  test('the theme follows the system', async ({ page }) => {
    await page.emulateMedia({ colorScheme: 'light' })
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
    await page.emulateMedia({ colorScheme: 'dark' })
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  })

  test('a legacy browser choice cannot override account appearance', async ({ page }) => {
    await page.emulateMedia({ colorScheme: 'light' })
    await page.addInitScript(() => localStorage.setItem('nucleus.theme', 'dark'))
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
    const box = await page.locator('main').evaluate((el) => el.ownerDocument.defaultView!.getComputedStyle(el).backgroundColor)
    expect(box).toBe('rgb(255, 255, 255)')
  })

  test('the frame shows the Core N lockup', async ({ page }) => {
    await page.goto('/')
    const lockup = page.getByRole('img', { name: 'Nucleus' }).first()
    await expect(lockup).toBeVisible()
    await expect(lockup.getByTestId('logo-n')).toHaveCount(1)
    const outlines = await lockup.getByTestId('wordmark').locator('> path').evaluateAll((paths) => paths.map((path) => path.getAttribute('d') ?? ''))
    expect(outlines.map(fingerprint)).toEqual(NUCLEUS_GLYPHS)
    await expect(lockup.getByTestId('wordmark')).toHaveAttribute('transform', /scale\([^ ,)]+\)$/)
    await expect(lockup.locator('text')).toHaveCount(0)
    expect(await lockup.evaluate((svg) => {
      const outer = svg.getBoundingClientRect()
      const wordmark = svg.querySelector('[data-testid="wordmark"]')!.getBoundingClientRect()
      return wordmark.width > 0 && wordmark.height > 0 && wordmark.left >= outer.left - 1 && wordmark.right <= outer.right + 1 && wordmark.top >= outer.top - 1 && wordmark.bottom <= outer.bottom + 1
    })).toBe(true)
    const themeFills: string[] = []
    for (const theme of ['light', 'dark']) {
      await page.evaluate((value) => { document.documentElement.dataset.theme = value }, theme)
      const [fill, background] = await lockup.evaluate((svg) => {
        const surface = svg.closest('[data-rail], [data-testid="frame-phone"], [data-testid="shell-box"]') ?? document.querySelector('main')!
        return [getComputedStyle(svg.querySelector('[data-testid="wordmark"]')!).fill, getComputedStyle(surface).backgroundColor]
      })
      expect(contrast(fill, background)).toBeGreaterThanOrEqual(4.5)
      themeFills.push(fill)
    }
    expect(themeFills[0]).not.toBe(themeFills[1])
    await page.emulateMedia({ forcedColors: 'active' })
    expect(await lockup.getByTestId('wordmark').evaluate((el) => getComputedStyle(el).fill)).toBe(
      await lockup.getByTestId('logo-n').evaluate((el) => getComputedStyle(el).stroke),
    )
    expect(await lockup.getByTestId('logo-core').evaluate((el) => getComputedStyle(el).fill)).toBe(
      await lockup.getByTestId('logo-n').evaluate((el) => getComputedStyle(el).stroke),
    )
    await expect(lockup.getByTestId('logo-halo')).toHaveCSS('display', 'none')
  })

  test('all logo reference lockups contain the mark and wordmark in one SVG', async ({ page }) => {
    const mockup = join(import.meta.dirname, '..', '..', '_bmad-output', 'planning-artifacts', 'ux-designs', 'ux-nucleus-2026-11-25', 'mockups', 'logo-n-options.html')
    await page.setContent(readFileSync(mockup, 'utf8'))
    const lockups = page.locator('.rail > svg.svg-lockup, .login > svg.svg-lockup')
    await expect(lockups).toHaveCount(32)
    await expect(page.locator('section.card .pan.d')).toHaveCount(8)
    await expect(page.locator('section.card .pan.l')).toHaveCount(8)
    await expect(page.locator('section.card .pan.d svg.svg-lockup')).toHaveCount(16)
    await expect(page.locator('section.card .pan.l svg.svg-lockup')).toHaveCount(16)
    const license = await page.locator('#inter-ofl-notice').evaluate((template) => (template as HTMLTemplateElement).content.textContent)
    expect(license?.trim()).toBe(readFileSync(join(import.meta.dirname, '..', 'public', 'inter-OFL.txt'), 'utf8').trim())
    // Collect all static lockups' facts in one browser call; the repeated
    // locator assertions and style reads previously cost hundreds of trips.
    const facts = await lockups.evaluateAll((svgs) => svgs.map((svg) => {
      const mark = svg.querySelector('g.mk')
      const wordmark = svg.querySelector('g.wm')
      const outer = svg.getBoundingClientRect()
      const inner = wordmark?.getBoundingClientRect()
      const surface = svg.closest('.rail') ?? svg.closest('.pan')!
      const style = getComputedStyle(surface)
      const referencesResolve = !!mark?.querySelector('path, rect, circle, ellipse') && [...mark.querySelectorAll('*')].every((element) => {
        const computed = getComputedStyle(element)
        const values = [element.getAttribute('mask'), element.getAttribute('clip-path'), computed.fill, computed.stroke]
        return values.every((value) => {
          const id = value?.match(/url\(["']?#([^"')]+)["']?\)/)?.[1]
          return !id || !!document.getElementById(id)
        })
      })
      return {
        label: svg.getAttribute('aria-label'),
        marks: svg.querySelectorAll('g.mk').length,
        wordmarks: svg.querySelectorAll('g.wm').length,
        outlines: [...svg.querySelectorAll('g.wm > path')].map((path) => path.getAttribute('d') ?? ''),
        transform: wordmark?.getAttribute('transform'),
        textElements: svg.querySelectorAll('text').length,
        fits: !!inner && inner.width > 0 && inner.height > 0 && inner.left >= outer.left - 1 && inner.right <= outer.right + 1 && inner.top >= outer.top - 1 && inner.bottom <= outer.bottom + 1,
        fill: wordmark ? getComputedStyle(wordmark).fill : '',
        background: style.backgroundColor,
        backgroundImage: style.backgroundImage,
        referencesResolve,
      }
    }))
    expect(facts).toHaveLength(32)
    for (const [index, fact] of facts.entries()) {
      const label = `lockup ${index + 1}`
      expect(fact.label, label).toBe('Nucleus')
      expect(fact.marks, label).toBe(1)
      expect(fact.wordmarks, label).toBe(1)
      expect(fact.outlines.map(fingerprint), label).toEqual(NUCLEUS_GLYPHS)
      expect(fact.transform, label).toMatch(/scale\([^ ,)]+\)$/)
      expect(fact.textElements, label).toBe(0)
      expect(fact.fits, label).toBe(true)
      for (const sample of backgroundSamples(fact.background, fact.backgroundImage)) {
        expect(contrast(fact.fill, sample), label).toBeGreaterThanOrEqual(4.5)
      }
      expect(fact.referencesResolve, label).toBe(true)
    }
    expect(await page.locator('.pan.l .wm').first().evaluate((el) => getComputedStyle(el).fill)).not.toBe(
      await page.locator('.pan.d .wm').first().evaluate((el) => getComputedStyle(el).fill),
    )
  })

  test('the frame margin applies on desktop and not on the phone layout', async ({ page }, info) => {
    await page.goto('/')
    await expect(page.locator('main')).toBeVisible()
    const width = page.viewportSize()!.width
    if (width < 600) {
      expect(info.project.name).toBe('phone-touch')
      const rect = (await page.locator('main').boundingBox())!
      expect(rect.x).toBe(0)
      expect(rect.width).toBe(width)
    } else {
      const rail = (await page.getByRole('navigation', { name: 'Workspace' }).boundingBox())!
      const box = (await page.locator('main').boundingBox())!
      expect(rail.x).toBe(14)
      expect(rail.width).toBe(260)
      expect(box.x).toBe(14 + 260 + 14)
    }
  })

  test('the favicon and app icon are served', async ({ request }) => {
    for (const icon of ['/favicon.svg', '/app-icon.svg']) {
      const res = await request.get(icon)
      expect(res.status()).toBe(200)
      expect(await res.text()).toContain('M13 37V11l22 26V11')
    }
  })
})
