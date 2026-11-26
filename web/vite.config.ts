/// <reference types="vitest/config" />
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// The dev server proxies every server route to `nucleus serve` on localhost.
const server = process.env.NUCLEUS_DEV_SERVER ?? 'http://127.0.0.1:7070'
const proxied = ['/api', '/mcp', '/events', '/healthz']

export default defineConfig({
  plugins: [react()],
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
    include: ['src/**/*.test.{ts,tsx}'],
  },
})
