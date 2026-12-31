// The Nucleus block tree as the editor sees it. This mirrors the Go
// registry in internal/doc/registry.go (story 3): type names, attrs and the
// URL rules are the same, so the editor's JSON is a valid doc tree.

export const SCHEMA_VERSION = 1

export interface DocMark {
  type: string
  attrs?: Record<string, unknown>
}

export interface DocNode {
  type: string
  attrs?: Record<string, unknown>
  content?: DocNode[]
  text?: string
  marks?: DocMark[]
}

export interface Doc {
  schemaVersion: number
  content: DocNode[]
}

/** Every block type; each carries a UUIDv7 `attrs.id`. */
export const BLOCK_TYPES = [
  'paragraph',
  'heading',
  'bulletList',
  'orderedList',
  'taskList',
  'listItem',
  'taskItem',
  'blockquote',
  'horizontalRule',
  'table',
  'tableRow',
  'tableHeader',
  'tableCell',
  'codeBlock',
  'htmlBlock',
  'callout',
  'toggle',
  'toggleSummary',
  'image',
  'attachment',
  'videoEmbed',
] as const

/** Inline types; they carry no id. */
export const INLINE_TYPES = ['text', 'hardBreak', 'pageLink', 'sectionLink', 'issueRef'] as const

/** Canonical mark order (registry order): link outermost, code innermost. */
export const MARK_ORDER = ['link', 'bold', 'italic', 'strike', 'highlight', 'code'] as const

/** GitHub alert kinds a callout may take; NOTE is the default. */
export const CALLOUT_TYPES = ['NOTE', 'TIP', 'IMPORTANT', 'WARNING', 'CAUTION'] as const
export type CalloutType = (typeof CALLOUT_TYPES)[number]

/** The kinds of a choice list, a task list's `choice` (doc.ChoiceOne, doc.ChoiceAny); one of things to do has none. */
export const CHOICES = ['one', 'any'] as const
export type Choice = (typeof CHOICES)[number]

/** Block types that show a block handle (UX P3). Text blocks never do. */
export const HANDLE_TYPES = new Set(['table', 'image', 'codeBlock', 'htmlBlock', 'attachment', 'videoEmbed'])

/** A lowercase canonical UUIDv7 with the RFC 9562 variant (doc.IsBlockID). */
export const BLOCK_ID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

/** A lowercase canonical UUID of any version (doc.checkUUID). */
export const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

/** doc.checkLanguage */
export const LANGUAGE_RE = /^[A-Za-z0-9_+#.-]*$/

const SCHEME_RE = /^([A-Za-z][A-Za-z0-9+.-]*):/

/**
 * doc.safeURL: http, https, mailto, nucleus and scheme-less URLs, and
 * nothing with control characters, spaces or angle brackets.
 */
export function safeURL(u: string): boolean {
  for (const ch of u) {
    const c = ch.codePointAt(0)!
    if (c < 0x20 || c === 0x7f || ch === ' ' || ch === '<' || ch === '>') return false
  }
  const m = SCHEME_RE.exec(u)
  if (!m) return true
  return ['http', 'https', 'mailto', 'nucleus'].includes(m[1].toLowerCase())
}

/**
 * What the link field saves: a bare host (`example.com/docs`) or a
 * protocol-relative URL (`//host/x`) gets https; the result must pass
 * safeURL. Null when it is not a usable link.
 */
export function linkHref(input: string): string | null {
  let v = input.trim()
  if (v === '') return null
  if (v.startsWith('//')) v = `https:${v}`
  // A host with a dot (example.com/docs) or a host:port (localhost:8080) is a web address.
  else if (/^[A-Za-z0-9-]+((\.[A-Za-z0-9-]+)+(?::\d+)?|:\d+)(?:[/?#]|$)/.test(v)) v = `https://${v}`
  return safeURL(v) ? v : null
}

// doc.videoURLRe, character for character.
const VIDEO_URL_RE = new RegExp(
  '^https?://(?:' +
    '(?:www\\.|m\\.)?youtube\\.com/(?:watch\\?v=|embed/|shorts/)[A-Za-z0-9_-]+(?:&[A-Za-z0-9_=-]+)*' +
    '|youtu\\.be/[A-Za-z0-9_-]+' +
    '|(?:www\\.|player\\.)?vimeo\\.com/(?:video/)?[0-9]+' +
    '|(?:www\\.)?loom\\.com/(?:share|embed)/[A-Za-z0-9]+' +
    ')$',
)

/** doc.IsVideoURL: a YouTube, Vimeo or Loom URL that becomes a video embed. */
export function isVideoURL(u: string): boolean {
  return VIDEO_URL_RE.test(u)
}

export interface VideoTarget {
  host: 'YouTube' | 'Vimeo' | 'Loom'
  /** The player URL for an iframe. */
  embed: string
}

// These origins are checked against the server's frame-src fixture.
export const VIDEO_EMBED_ORIGINS = {
  youtube: 'https://www.youtube-nocookie.com',
  vimeo: 'https://player.vimeo.com',
  loom: 'https://www.loom.com',
} as const

/** The player for an allowlisted video URL, or null. */
export function videoTarget(u: string): VideoTarget | null {
  if (!isVideoURL(u)) return null
  let m = /youtube\.com\/(?:watch\?v=|embed\/|shorts\/)([A-Za-z0-9_-]+)/.exec(u) ?? /youtu\.be\/([A-Za-z0-9_-]+)/.exec(u)
  if (m) return { host: 'YouTube', embed: `${VIDEO_EMBED_ORIGINS.youtube}/embed/${m[1]}` }
  m = /vimeo\.com\/(?:video\/)?([0-9]+)/.exec(u)
  if (m) return { host: 'Vimeo', embed: `${VIDEO_EMBED_ORIGINS.vimeo}/video/${m[1]}` }
  m = /loom\.com\/(?:share|embed)\/([A-Za-z0-9]+)/.exec(u)
  if (m) return { host: 'Loom', embed: `${VIDEO_EMBED_ORIGINS.loom}/embed/${m[1]}` }
  return null
}

/** How an image src renders: https loads, an uploaded file shows its frame, anything else is not shown. */
export function imageSource(src: string): { kind: 'https'; url: string } | { kind: 'file'; fileId: string } | { kind: 'other' } {
  if (/^https:\/\//i.test(src)) return { kind: 'https', url: src }
  const m = /^nucleus:\/\/file\/([0-9a-f-]{36})$/.exec(src)
  if (m && UUID_RE.test(m[1])) return { kind: 'file', fileId: m[1] }
  return { kind: 'other' }
}
