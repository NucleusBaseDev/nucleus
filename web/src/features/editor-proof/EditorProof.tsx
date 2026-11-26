import { useEffect, useRef, useState } from 'react'
import { NucleusEditor } from '../../editor/Editor'
import type { Doc } from '../../editor/schema/model'
import { loadProofDoc, saveProofDoc } from './storage'
import './editor-proof.css'

/** How long typing pauses before the proof page writes local storage. */
const SAVE_DELAY_MS = 400

/**
 * The /editor proof page (owner decision, story 4): the editor on its own,
 * kept in this browser's local storage and seeded with a sample of every
 * block. No server state. Replaced by real pages in story 6.
 */
export function EditorProof() {
  const [{ doc: initial, canSave }] = useState(loadProofDoc)
  const pending = useRef<(() => Doc) | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)

  useEffect(() => {
    const flush = () => {
      clearTimeout(timer.current)
      const read = pending.current
      pending.current = null
      if (read) saveProofDoc(read())
    }
    const onHide = () => document.visibilityState === 'hidden' && flush()
    window.addEventListener('pagehide', flush)
    document.addEventListener('visibilitychange', onHide)
    return () => {
      window.removeEventListener('pagehide', flush)
      document.removeEventListener('visibilitychange', onHide)
      flush()
    }
  }, [])

  const onChange = (read: () => Doc) => {
    // An unloadable stored value is kept as it is; this session is not saved.
    if (!canSave) return
    pending.current = read
    clearTimeout(timer.current)
    timer.current = setTimeout(() => {
      const r = pending.current
      pending.current = null
      if (r) saveProofDoc(r())
    }, SAVE_DELAY_MS)
  }

  return (
    <section className="editor-proof" aria-labelledby="editor-proof-title">
      <h2 id="editor-proof-title" className="editor-proof-title">
        Editor proof
      </h2>
      <p className="editor-proof-note">
        {canSave
          ? 'Kept in this browser only. Pages replace this in a later release.'
          : 'The saved copy in this browser could not be opened, so this is the sample. Changes here are not saved and the saved copy is left as it was.'}
      </p>
      <NucleusEditor initial={initial} onChange={onChange} label="Page content" />
    </section>
  )
}
