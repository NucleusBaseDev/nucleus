import { useEffect, useState } from 'react'

/** One field of an issue. `stays`: it shows with or without a value. */
export type Foldable = { id: string; filled: boolean; stays?: boolean }

/** What an issue's fields were while it is open: the History panel, or the phone's width, may take them off the screen for a while. */
export type FoldMemory = { open: boolean; kept: string[] }

/** Where the fields start from, and where they write it down. */
export type Folds = { memory: FoldMemory; remember: (now: FoldMemory) => void }

/**
 * Which fields show, and which fold behind "4 empty fields" (FEN-328). A field
 * that was filled while it is on the screen stays where it is when it is
 * cleared; one that gets a value leaves the fold once its picker (`picking`) has
 * closed. Opening the picker of a folded field, as its key does, opens the fold.
 * Who may only read sees no empty fields.
 */
export function useFoldedFields<F extends Foldable>(fields: F[], picking: string | null, canEdit: boolean, { memory, remember }: Folds) {
  const [open, setOpen] = useState(memory.open)
  const [kept, setKept] = useState(memory.kept)
  const added = fields.filter((f) => f.filled && f.id !== picking && !kept.includes(f.id)).map((f) => f.id)
  if (added.length) setKept([...kept, ...added])
  const shows = (f: F) => f.stays || (canEdit ? kept.includes(f.id) || added.includes(f.id) : f.filled)
  const shown = fields.filter(shows)
  const folded = canEdit ? fields.filter((f) => !shows(f)) : []
  if (!open && folded.some((f) => f.id === picking)) setOpen(true)
  useEffect(() => remember({ open, kept }), [remember, open, kept])
  return { shown, folded, open, toggle: () => setOpen(!open) }
}
