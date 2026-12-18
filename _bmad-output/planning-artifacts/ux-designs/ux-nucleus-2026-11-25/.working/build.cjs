// Inline the app's tokens.css into a mockup and screenshot each .sheet element.
// Usage: node build.cjs <name> (reads <name>.src.html, writes <name>.html and <name>-<sheet>.png)
const fs = require('fs')
const path = require('path')
const repo = path.resolve(__dirname, '../../../../..')
const { chromium } = require(path.join(repo, 'web/node_modules/playwright'))

const name = process.argv[2]
const dir = __dirname
const tokens = fs.readFileSync(path.join(repo, 'web/src/ui/tokens.css'), 'utf8')
const src = fs.readFileSync(path.join(dir, `${name}.src.html`), 'utf8')
const out = path.join(dir, `${name}.html`)
fs.writeFileSync(out, src.replace('/*TOKENS*/', () => tokens))

;(async () => {
  const browser = await chromium.launch()
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 }, deviceScaleFactor: 2 })
  await page.goto('file:///' + out.replace(/\\/g, '/'))
  await page.waitForTimeout(300)
  for (const el of await page.$$('.sheet')) {
    const id = await el.getAttribute('id')
    const file = path.join(dir, `${name}-${id.replace('sheet-', '')}.png`)
    await el.screenshot({ path: file })
    console.log(file)
  }
  await browser.close()
})()
