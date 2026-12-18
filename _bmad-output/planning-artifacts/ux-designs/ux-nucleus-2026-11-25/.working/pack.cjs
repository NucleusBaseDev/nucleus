// Pack a built mockup into a small KB :::html block: keep only the custom
// properties the mockup uses (and what they reference), strip comments and
// indentation, and write <name>.kb.md holding the base64 directive.
const fs = require('fs')
const path = require('path')
const repo = path.resolve(__dirname, '../../../../..')
const name = process.argv[2]
const dir = __dirname
const src = fs.readFileSync(path.join(dir, `${name}.src.html`), 'utf8')
const tokens = fs.readFileSync(path.join(repo, 'web/src/ui/tokens.css'), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')

// Split tokens into rule blocks: selector { decls }
const rules = []
const re = /([^{}]+)\{([^{}]*)\}/g
let m
while ((m = re.exec(tokens))) {
  const sel = m[1].trim()
  if (sel.startsWith('@')) continue
  const decls = []
  for (const d of m[2].split(';')) {
    const i = d.indexOf(':')
    if (i < 0) continue
    decls.push([d.slice(0, i).trim(), d.slice(i + 1).trim().replace(/\s+/g, ' ')])
  }
  rules.push({ sel: sel.replace(/\s+/g, ' '), decls })
}
// Only the theme-neutral :root block and the light and dark theme blocks.
const keep = rules.filter((r) => [':root, .theme-sample', ":root, [data-theme='dark']", "[data-theme='light']", ':root, [data-theme]'].includes(r.sel))

const defs = new Map()
for (const r of keep) for (const [k, v] of r.decls) if (k.startsWith('--')) defs.set(k, (defs.get(k) || '') + ' ' + v)
const used = new Set()
const visit = (text) => {
  for (const v of text.match(/--[a-z0-9-]+/g) || []) {
    if (used.has(v) || !defs.has(v)) continue
    used.add(v)
    visit(defs.get(v))
  }
}
visit(src)

let css = ''
for (const r of keep) {
  const ds = r.decls.filter(([k]) => !k.startsWith('--') || used.has(k))
  if (ds.length) css += `${r.sel}{${ds.map(([k, v]) => `${k}:${v}`).join(';')}}`
}

const min = src
  .replace('/*TOKENS*/', () => css)
  .replace(/\/\*[\s\S]*?\*\//g, '')
  .replace(/^\s+/gm, '')
  .replace(/\n+/g, '\n')
const out = path.join(dir, `${name}.kb.html`)
fs.writeFileSync(out, min)
const b64 = Buffer.from(min).toString('base64')
fs.writeFileSync(path.join(dir, `${name}.kb.md`), `:::html{base64=${b64}}\n:::\n`)
console.log(`html ${min.length} bytes, base64 ${b64.length} chars, ${used.size} tokens kept`)
