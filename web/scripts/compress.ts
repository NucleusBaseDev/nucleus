// Writes a Brotli and a gzip copy beside each text file of the web build, for
// the server to send to browsers that accept one (internal/adapter/http,
// compressed.go). vite.config.ts runs it at the end of a build.
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { brotliCompressSync, constants, gzipSync } from 'node:zlib'

/** Fonts and most images are compressed already. index.html is left out: the server writes its build id into it. */
const TEXT = /\.(?:js|css|svg|txt|json|webmanifest)$/

/** Below this, a copy saves less than the header that names it is worth. */
const MIN_BYTES = 1024

/** Compresses the text files under dir. A copy that isn't smaller is not kept. */
export function compressBuild(dir: string) {
  for (const entry of readdirSync(dir, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile() || !TEXT.test(entry.name)) continue
    const file = join(entry.parentPath, entry.name)
    const plain = readFileSync(file)
    if (plain.length < MIN_BYTES) continue
    const copies = {
      '.br': brotliCompressSync(plain, { params: { [constants.BROTLI_PARAM_MODE]: constants.BROTLI_MODE_TEXT, [constants.BROTLI_PARAM_SIZE_HINT]: plain.length } }),
      '.gz': gzipSync(plain, { level: 9 }),
    }
    for (const [ext, copy] of Object.entries(copies)) if (copy.length < plain.length) writeFileSync(file + ext, copy)
  }
}
