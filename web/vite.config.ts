/// <reference types="vitest/config" />
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import react from '@vitejs/plugin-react'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'

// The dev server proxies every server route to `nucleus serve` on localhost.
const server = process.env.NUCLEUS_DEV_SERVER ?? 'http://127.0.0.1:7070'
const proxied = ['/api', '/mcp', '/events', '/healthz', '/html-preview', '/files']

export default defineConfig({
  plugins: [
    react(),
    {
      name: 'nucleus-shell',
      apply: 'build',
      enforce: 'post',
      generateBundle(_, bundle) {
        const index = bundle['index.html']
        if (index?.type !== 'asset') this.error('Missing shell HTML')
        const urls = Array.from(String(index.source).matchAll(/(?:src|href)="(\/assets\/[\w.-]+-[\w-]+\.(?:js|css))"/g), (m) => m[1])
        if (!urls.length || urls.some((url) => !bundle[url.slice(1)])) this.error('Missing shell assets')
        const hash = createHash('sha256').update(JSON.stringify(urls)).digest('hex')
        const worker = readFileSync(new URL('./src/data/shell-worker.js', import.meta.url), 'utf8')
        this.emitFile({
          type: 'asset', fileName: 'sw.js',
          source: worker.replace('__SHELL_URLS__', JSON.stringify(urls)).replace('__SHELL_HASH__', hash),
        })
      },
    },
  ],
  resolve: {
    // Radix's scroll lock injects <style> tags, which the CSP refuses (AD-33).
    alias: [
      { find: /^react-style-singleton$/, replacement: fileURLToPath(new URL('./src/ui/cspStyleSingleton.ts', import.meta.url)) },
    ],
  },
  build: {
    // Embedded into the binary by internal/adapter/http (go:embed dist).
    outDir: '../internal/adapter/http/dist',
    emptyOutDir: true,
  },
  server: {
    proxy: Object.fromEntries(proxied.map((p) => [p, { target: server, changeOrigin: false }])),
  },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.{ts,tsx}', 'scripts/**/*.test.ts'],
    // The contrast and outline tests read the style sheets' text.
    css: { include: [/\.css/] },
    // Off unless asked for: `dev coverage` compares the total with .coverage.json.
    coverage: {
      provider: 'v8',
      include: ['src/**/*.{ts,tsx}'],
      exclude: ['src/**/*.{test,stories}.{ts,tsx}'],
      reporter: ['json-summary'],
      reportsDirectory: '../test-results/coverage',
    },
  },
})
