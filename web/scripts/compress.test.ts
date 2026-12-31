// @vitest-environment node
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { brotliDecompressSync, gunzipSync } from 'node:zlib'
import { afterEach, beforeEach, expect, it } from 'vitest'
import { compressBuild } from './compress.ts'

let dir = ''
beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), 'compress-'))
  mkdirSync(join(dir, 'assets'))
})
afterEach(() => rmSync(dir, { recursive: true, force: true }))

const text = 'const answer = 42\n'.repeat(200)

it('writes copies beside a text file that decompress to it', () => {
  const file = join(dir, 'assets', 'app-1.js')
  writeFileSync(file, text)
  compressBuild(dir)
  expect(readFileSync(file, 'utf8')).toBe(text)
  expect(brotliDecompressSync(readFileSync(file + '.br')).toString()).toBe(text)
  expect(gunzipSync(readFileSync(file + '.gz')).toString()).toBe(text)
})

it('leaves out fonts, small files and the page the server fills in', () => {
  writeFileSync(join(dir, 'assets', 'inter-1.woff2'), text)
  writeFileSync(join(dir, 'small.js'), 'const a = 1')
  writeFileSync(join(dir, 'index.html'), text)
  compressBuild(dir)
  for (const name of ['assets/inter-1.woff2', 'small.js', 'index.html']) {
    expect(existsSync(join(dir, name + '.br')), name).toBe(false)
    expect(existsSync(join(dir, name + '.gz')), name).toBe(false)
  }
})
