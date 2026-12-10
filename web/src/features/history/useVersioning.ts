import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError, type VersionItemKind } from '../../data/client'
import { skippedCopy } from '../../data/history'
import { useHistory } from '../../data/historyHooks'
import { announce } from '../../ui/announce'

/** How long "Version {n} saved" stays in the Save status. */
export const SAVED_MS = 4000

export type Versioning = ReturnType<typeof useVersioning>

/** History shows in the side panel: while that is hidden it counts as closed, and asking for it shows both. */
export function inSidePanel(v: Versioning, shown: boolean, show: () => void): Versioning {
  if (shown) return v
  const open = () => {
    show()
    v.setOpen(true)
  }
  return { ...v, open: false, toggle: open, setOpen: (next) => (next === true ? open() : v.setOpen(next)) }
}

/** A restore's outcome, or why it failed (with Try again when it may work). */
export type RestoreNote = { text: string; retry?: () => void }

export const EXPIRED_COPY = 'This version is no longer available. Older versions are removed after the retention period.'

/**
 * Versions of one page or issue on its screen (story 9): ⌘S (and the
 * "⌘S Save version" control) saves a version after flushing autosave, the
 * History panel's open state and previewed version, and Restore with its
 * report of skipped fields. `isPaused` (a stale notice, an unconfirmed
 * item) disables ⌘S. `revision` reads the item's current revision: a
 * restore names it, once this tab's own writes to the item are answered.
 * Answers for an item the screen no longer shows (J/K) are ignored.
 */
export function useVersioning(opts: {
  orgId: string
  kind: VersionItemKind
  itemId: string
  flush: () => void
  revision: () => number | undefined
  isPaused?: () => boolean
  onRestored?: () => void
  /** A read-only role: no Save version (⌘S does nothing) and no Restore. */
  readOnly?: boolean
}) {
  const h = useHistory()
  const { orgId, kind, itemId } = opts
  const [saved, setSaved] = useState<string | null>(null)
  const [open, setOpen] = useState(false)
  const [previewId, setPreviewId] = useState<string | null>(null)
  const [note, setNote] = useState<RestoreNote | null>(null)
  const [restoring, setRestoring] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const latest = useRef(opts)
  useEffect(() => {
    latest.current = opts
  })
  useEffect(() => () => clearTimeout(timer.current), [])
  // Another item (J/K): the panel stays as it is; its selection, note and in-flight state do not.
  const [forItem, setForItem] = useState(itemId)
  if (forItem !== itemId) {
    setForItem(itemId)
    setPreviewId(null)
    setNote(null)
    setRestoring(false)
    setSaved(null)
  }
  const current = (id: string) => latest.current.itemId === id

  const flash = useCallback((text: string, politeness: 'polite' | 'assertive' = 'polite') => {
    setSaved(text)
    announce(text, politeness)
    clearTimeout(timer.current)
    timer.current = setTimeout(() => setSaved(null), SAVED_MS)
  }, [])

  const save = useCallback(async () => {
    if (latest.current.isPaused?.()) return
    latest.current.flush()
    try {
      const r = await h.saveVersion(orgId, kind, itemId)
      if (current(itemId)) flash(r.details?.unchanged ? `No changes since version ${r.version.number}` : `Version ${r.version.number} saved`)
    } catch {
      if (current(itemId)) flash('Couldn’t save a version', 'assertive')
    }
  }, [h, orgId, kind, itemId, flash])

  // ⌘S / Ctrl+S anywhere on the screen, the editor included; the browser's Save page never opens.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== 's') return
      e.preventDefault()
      if (!latest.current.readOnly) void save()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [save])

  const restore = useCallback(
    async function run(versionId: string, number: number): Promise<void> {
      const say = (n: RestoreNote, politeness: 'polite' | 'assertive') => {
        if (!current(itemId)) return
        setNote(n)
        announce(n.text, politeness)
      }
      latest.current.flush()
      setRestoring(true)
      setNote(null)
      try {
        // The base is the revision after this tab's own pending writes.
        await h.settled(itemId)
        const r = await h.restore(orgId, kind, itemId, versionId, latest.current.revision() ?? 0)
        if (!current(itemId)) return
        setPreviewId(null)
        const text = r.details?.unchanged
          ? `Already at version ${number}.`
          : [`Restored version ${number}.`, ...r.skipped.map((s) => skippedCopy(kind, s))].join(' ')
        say({ text }, r.skipped.length ? 'assertive' : 'polite')
        latest.current.onRestored?.()
      } catch (err) {
        const code = err instanceof ApiError ? err.code : 'unavailable'
        if (code === 'stale_revision') {
          // Someone changed it since: show the latest state and let the user choose again.
          await h.reload(kind, orgId, itemId).catch(() => undefined)
          if (current(itemId)) latest.current.onRestored?.()
          say({ text: `This ${kind} changed since you chose this version. Check it and restore again.` }, 'assertive')
        } else if (code === 'not_found') {
          say({ text: EXPIRED_COPY }, 'assertive')
        } else {
          say({ text: 'Couldn’t restore this version.', retry: () => void run(versionId, number) }, 'assertive')
        }
      } finally {
        if (current(itemId)) setRestoring(false)
      }
    },
    [h, orgId, kind, itemId],
  )

  const toggle = useCallback(() => {
    setOpen((o) => {
      if (o) setPreviewId(null)
      return !o
    })
  }, [])

  const preview = useCallback((id: string | null) => {
    if (id) latest.current.flush()
    setPreviewId(id)
  }, [])

  const readOnly = !!opts.readOnly
  return { saved, save, open, setOpen, toggle, previewId, preview, restore, restoring, note, dismissNote: () => setNote(null), readOnly }
}

/**
 * Revert from an activity entry (FEN-50): once the item is ready, show the
 * side panel and open History with that version previewed, as a diff
 * against the current item. Runs once per version id.
 */
export function useOpenVersion(v: Versioning, versionId: string | undefined, ready: boolean, show: () => void) {
  const done = useRef<string | undefined>(undefined)
  useEffect(() => {
    if (!versionId || !ready || done.current === versionId) return
    done.current = versionId
    show()
    v.setOpen(true)
    v.preview(versionId)
  }, [v, versionId, ready, show])
}
