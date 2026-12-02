import { describe, expect, it } from 'vitest'
import { BLOCK_ID_RE, LANGUAGE_RE, UUID_RE, VIDEO_EMBED_ORIGINS, isVideoURL, linkHref, safeURL, videoTarget } from './schema/model'

// The same vectors as internal/doc/rules_test.go: the TS copies of the Go
// rules must agree with Go on every case.
type Cases = { accept: string[]; reject: string[] }
const files = import.meta.glob<Record<string, Cases>>('../../../testdata/urlrules.json', { eager: true, import: 'default' })
const vectors = Object.values(files)[0]
const videoFiles = import.meta.glob<{ url: string; origin: string }[]>('../../../testdata/video-hosts.json', { eager: true, import: 'default' })
const videoHosts = Object.values(videoFiles)[0]

it('emits the video origins allowed by the server CSP fixture', () => {
  expect(videoHosts.length).toBeGreaterThan(0)
  for (const { url, origin } of videoHosts) expect(new URL(videoTarget(url)!.embed).origin).toBe(origin)
  const allowed = new Set(videoHosts.map((v) => v.origin))
  expect(new Set(Object.values(VIDEO_EMBED_ORIGINS))).toEqual(allowed)
  for (const url of vectors.videoURL.accept) {
    expect(allowed.has(new URL(videoTarget(url)!.embed).origin), url).toBe(true)
  }
})

const rules: Record<string, (s: string) => boolean> = {
  safeURL,
  videoURL: isVideoURL,
  uuid: (s) => UUID_RE.test(s),
  blockId: (s) => BLOCK_ID_RE.test(s),
  language: (s) => LANGUAGE_RE.test(s),
}

describe('rules shared with internal/doc', () => {
  it('reads the vectors', () => expect(vectors).toBeTruthy())
  for (const [name, fn] of Object.entries(rules)) {
    it(name, () => {
      const c = vectors[name]
      expect(c.accept.length).toBeGreaterThan(0)
      expect(c.reject.length).toBeGreaterThan(0)
      for (const s of c.accept) expect(fn(s), `${name} should accept ${JSON.stringify(s)}`).toBe(true)
      for (const s of c.reject) expect(fn(s), `${name} should reject ${JSON.stringify(s)}`).toBe(false)
    })
  }
})

describe('linkHref', () => {
  it('adds https to a bare host or a protocol-relative URL', () => {
    expect(linkHref('example.com/docs')).toBe('https://example.com/docs')
    expect(linkHref('//cdn.example.com/x')).toBe('https://cdn.example.com/x')
    expect(linkHref('localhost:8080/x')).toBe('https://localhost:8080/x')
    expect(linkHref('https://example.com')).toBe('https://example.com')
    expect(linkHref('mailto:a@b.c')).toBe('mailto:a@b.c')
    expect(linkHref('/relative')).toBe('/relative')
  })
  it('refuses unsafe links', () => {
    expect(linkHref('javascript:alert(1)')).toBeNull()
    expect(linkHref('data:text/html,x')).toBeNull()
    expect(linkHref('   ')).toBeNull()
  })
})
