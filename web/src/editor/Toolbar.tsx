import type { Editor } from '@tiptap/core'
import { TextSelection } from '@tiptap/pm/state'
import { useEditorState } from '@tiptap/react'
import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent, type RefObject } from 'react'
import { CodeIcon, HighlightIcon, IssueIcon, LinkIcon } from './icons'
import { TOOLBAR_DISMISS, TOOLBAR_FOCUS, TOOLBAR_LINK } from './keys'
import { openLinkPicker } from './links'
import { linkHref } from './schema/model'
import { useRelayout } from './useRelayout'
import { classes } from '../ui/classes'
import styles from './Toolbar.module.css'

interface Sel {
  show: boolean
  from: number
  to: number
  bold: boolean
  italic: boolean
  code: boolean
  highlight: boolean
  link: boolean
  href: string
  /** The selection lies inside one textblock that takes inline content (the Issue chip can replace it). */
  oneBlock: boolean
}

const HIDDEN: Sel = { show: false, from: 0, to: 0, bold: false, italic: false, code: false, highlight: false, link: false, href: '', oneBlock: false }

/** The ⌘ key on Apple platforms, Ctrl elsewhere (as TipTap's Mod-). */
const MOD = typeof navigator !== 'undefined' && /Mac|iPhone|iPad|iPod/.test(navigator.platform) ? 'Meta' : 'Control'

const MARK_BUTTONS = [
  { mark: 'bold', label: 'Bold', keys: `${MOD}+B`, glyph: <b>B</b> },
  { mark: 'italic', label: 'Italic', keys: `${MOD}+I`, glyph: <i>I</i> },
  { mark: 'link', label: 'Link', keys: `${MOD}+Shift+K`, glyph: <LinkIcon /> },
  { mark: 'code', label: 'Code', keys: `${MOD}+E`, glyph: <CodeIcon /> },
  { mark: 'highlight', label: 'Highlight', keys: `${MOD}+Shift+H`, glyph: <HighlightIcon /> },
] as const

/** The toolbar's "Issue" link button (with links): opens the issue picker; the chip replaces the selection. */
const ISSUE_BUTTON = { mark: 'issue', label: 'Link to issue', keys: undefined, glyph: <IssueIcon /> } as const

/**
 * The floating formatting toolbar: shown only on a non-empty text
 * selection (never while typing), an ARIA toolbar that Alt+F10 enters,
 * ←/→ between buttons, Esc back to the text. With links it ends with the
 * Issue button, which opens the issue picker for the selection.
 */
export function Toolbar({ editor, host, links = false }: { editor: Editor; host: RefObject<HTMLDivElement | null>; links?: boolean }) {
  const [focusInside, setFocusInside] = useState(false)
  const [dismissed, setDismissed] = useState<string | null>(null)
  // The link field and its error belong to one selection; a new selection closes them.
  const [linkFor, setLinkFor] = useState<string | null>(null)
  const [href, setHref] = useState('')
  const [error, setError] = useState<{ key: string; text: string } | null>(null)
  const [pointerDown, setPointerDown] = useState(false)
  const [pos, setPos] = useState<{ left: number; top: number; below: boolean } | null>(null)
  const bar = useRef<HTMLDivElement>(null)
  const buttons = useRef<(HTMLButtonElement | null)[]>([])
  const input = useRef<HTMLInputElement>(null)
  /** Set when the link field opens; focus moves into it once the toolbar is placed (a hidden field cannot take focus). */
  const focusLink = useRef(false)
  const errorId = useId()
  const [current, setCurrent] = useState(0)

  const sel = useEditorState({
    editor,
    selector: ({ editor: e }): Sel => {
      const s = e.state.selection
      const text = s instanceof TextSelection && !s.empty && !s.$from.parent.type.spec.code && s.$from.parent.inlineContent
      // Typing (an empty selection) yields the same value every time, so the toolbar never re-renders then.
      if (!text) return HIDDEN
      return {
        show: true,
        from: s.from,
        to: s.to,
        bold: e.isActive('bold'),
        italic: e.isActive('italic'),
        code: e.isActive('code'),
        highlight: e.isActive('highlight'),
        link: e.isActive('link'),
        href: (e.getAttributes('link').href as string | undefined) ?? '',
        oneBlock: s.$from.sameParent(s.$to) && s.$from.parent.inlineContent && !s.$from.parent.type.spec.code,
      }
    },
  })
  const [focused, setFocused] = useState(false)
  useEffect(() => {
    const on = () => setFocused(true)
    const off = () => setFocused(false)
    editor.on('focus', on)
    editor.on('blur', off)
    const down = (e: PointerEvent) => e.pointerType === 'mouse' && setPointerDown(true)
    // A missed pointerup (cancelled gesture, window switch) must not hide the toolbar for good.
    const up = () => setPointerDown(false)
    const dom = editor.view.dom
    dom.addEventListener('pointerdown', down)
    document.addEventListener('pointerup', up)
    document.addEventListener('pointercancel', up)
    window.addEventListener('blur', up)
    return () => {
      editor.off('focus', on)
      editor.off('blur', off)
      dom.removeEventListener('pointerdown', down)
      document.removeEventListener('pointerup', up)
      document.removeEventListener('pointercancel', up)
      window.removeEventListener('blur', up)
    }
  }, [editor])

  const buttonList = links && sel.oneBlock ? [...MARK_BUTTONS, ISSUE_BUTTON] : MARK_BUTTONS
  const key = `${sel.from}:${sel.to}`
  const visible = sel.show && !pointerDown && (focused || focusInside) && dismissed !== key
  const relayout = useRelayout(host, visible)

  const linkMode = linkFor === key
  const linkError = error?.key === key ? error.text : ''
  const setLinkError = (text: string) => setError(text ? { key, text } : null)
  const closeLink = () => setLinkFor(null)

  // Requests from the editor's keys (keys.ts).
  useEffect(() => {
    const dom = editor.view.dom
    const onFocus = (e: Event) => {
      if (!sel.show) return
      e.preventDefault()
      setDismissed(null)
      requestAnimationFrame(() => buttons.current[0]?.focus())
    }
    const onLink = (e: Event) => {
      if (!sel.show) {
        // Caret inside a link: select the whole link and edit it.
        if (!editor.isActive('link')) return
        editor.chain().extendMarkRange('link').run()
      }
      e.preventDefault()
      const { from, to } = editor.state.selection
      setDismissed(null)
      setHref((editor.getAttributes('link').href as string | undefined) ?? '')
      setLinkFor(`${from}:${to}`)
      focusLink.current = true
    }
    const onDismiss = (e: Event) => {
      if (!visible) return
      e.preventDefault()
      setDismissed(key)
    }
    dom.addEventListener(TOOLBAR_FOCUS, onFocus)
    dom.addEventListener(TOOLBAR_LINK, onLink)
    dom.addEventListener(TOOLBAR_DISMISS, onDismiss)
    return () => {
      dom.removeEventListener(TOOLBAR_FOCUS, onFocus)
      dom.removeEventListener(TOOLBAR_LINK, onLink)
      dom.removeEventListener(TOOLBAR_DISMISS, onDismiss)
    }
  }, [editor, sel.show, visible, key])

  useLayoutEffect(() => {
    if (!visible || !host.current || !bar.current) {
      setPos(null)
      return
    }
    const view = editor.view
    const box = host.current.getBoundingClientRect()
    const a = view.coordsAtPos(sel.from, 1)
    const b = view.coordsAtPos(sel.to, -1)
    const w = bar.current.offsetWidth
    const h = bar.current.offsetHeight
    const sameLine = Math.abs(a.top - b.top) < 4
    const mid = sameLine ? (a.left + b.right) / 2 : a.left + 40
    const left = Math.max(0, Math.min(mid - box.left - w / 2, box.width - w))
    const below = a.top - h - 12 < 8
    const top = below ? b.bottom - box.top + 10 : a.top - box.top - h - 10
    setPos({ left, top, below })
  }, [visible, sel.from, sel.to, linkMode, editor, host, relayout])

  useEffect(() => {
    if (focusLink.current && linkMode && pos) {
      focusLink.current = false
      input.current?.focus()
    }
  }, [linkMode, pos])

  if (!visible) return null

  const toggle = (mark: string) => {
    if (mark === 'issue') {
      const { from, to } = editor.state.selection
      openLinkPicker(editor.view.dom, { mode: 'issue', query: editor.state.doc.textBetween(from, to, ' ').slice(0, 60) })
      return
    }
    if (mark === 'link') {
      editor.view.dom.dispatchEvent(new Event(TOOLBAR_LINK, { cancelable: true }))
      return
    }
    editor.chain().focus().toggleMark(mark).run()
  }

  // Back to the text synchronously, caret after the link: TipTap's focus()
  // waits a frame, so keys typed right after Apply would land in the field.
  const backToText = () => {
    closeLink()
    editor.view.focus()
    editor.commands.setTextSelection(editor.state.selection.to)
  }

  const applyLink = () => {
    const raw = href.trim()
    if (raw === '') {
      editor.commands.unsetNucleusLink()
      backToText()
      return
    }
    const v = linkHref(raw)
    if (!v) {
      setLinkError('Use an http, https, mailto or nucleus link.')
      return
    }
    editor.commands.setNucleusLink(v)
    backToText()
  }

  const onBarKey = (e: KeyboardEvent) => {
    if (linkMode) return
    const n = buttonList.length
    if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
      e.preventDefault()
      const next = (current + (e.key === 'ArrowRight' ? 1 : -1) + n) % n
      setCurrent(next)
      buttons.current[next]?.focus()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      editor.view.focus()
    }
  }

  return (
    <div
      ref={bar}
      className={styles.toolbar}
      role="toolbar"
      aria-label="Formatting"
      aria-orientation="horizontal"
      data-testid="toolbar"
      data-below={pos?.below || undefined}
      style={pos ? { left: pos.left, top: pos.top } : { visibility: 'hidden' }}
      onKeyDown={onBarKey}
      onFocus={() => setFocusInside(true)}
      onBlur={(e) => {
        if (!bar.current?.contains(e.relatedTarget as Node)) setFocusInside(false)
      }}
    >
      {linkMode ? (
        <form
        noValidate
          className={styles.linkForm}
          onSubmit={(e) => {
            e.preventDefault()
            applyLink()
          }}
        >
          <input
            ref={input}
            type="text"
            inputMode="url"
            className={styles.linkInput}
            aria-label="Link address"
            aria-invalid={linkError ? true : undefined}
            aria-describedby={errorId}
            placeholder="https://"
            value={href}
            onChange={(e) => {
              setHref(e.target.value)
              setError(null)
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                e.preventDefault()
                e.stopPropagation()
                closeLink()
                editor.view.focus()
              }
            }}
          />
          <button type="submit" className={classes(styles.toolbarButton, styles.textButton)}>
            Apply
          </button>
          {sel.link && (
            <button
              type="button"
              className={classes(styles.toolbarButton, styles.textButton)}
              onClick={() => {
                editor.commands.unsetNucleusLink()
                backToText()
              }}
            >
              Remove
            </button>
          )}
          {/* Always mounted, so a new error is announced; only its text changes. */}
          <span id={errorId} className={styles.linkProblem} role="status" data-empty={linkError ? undefined : ''}>
            {linkError}
          </span>
        </form>
      ) : (
        buttonList.map((b, i) => (
          <button
            key={b.mark}
            ref={(el) => {
              buttons.current[i] = el
            }}
            type="button"
            className={styles.toolbarButton}
            aria-label={b.label}
            aria-pressed={b.mark === 'issue' ? undefined : sel[b.mark]}
            aria-keyshortcuts={b.keys}
            tabIndex={i === current ? 0 : -1}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => toggle(b.mark)}
            onFocus={() => setCurrent(i)}
          >
            {b.glyph}
          </button>
        ))
      )}
    </div>
  )
}
