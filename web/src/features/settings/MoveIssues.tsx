import { useId, useState } from 'react'
import { Confirm } from '../../ui/Confirm'
import { Select, type SelectOption } from '../../ui/Select'
import field from '../../ui/field.module.css'

/** "12 issues use this status, 2 of them in the trash." */
function inWords(noun: string, issues: number, trashed: number) {
  if (issues === 1) return `1 issue uses this ${noun}${trashed ? ', and it is in the trash' : ''}.`
  const inTrash = trashed === issues ? 'all of them in the trash' : `${trashed} of them in the trash`
  return `${issues} issues use this ${noun}${trashed ? `, ${inTrash}` : ''}.`
}

/** Asks where the issues of a status or issue type should go before it is removed. */
export function MoveIssues({ noun, name, issues, trashed, targets, onMove, onClose, returnFocus }: {
  /** "status" or "issue type". */
  noun: string
  name: string
  issues: number
  /** How many of them are in the trash. */
  trashed: number
  targets: SelectOption[]
  /** Moves them and removes it: null when it went through, else why not. */
  onMove: (to: string) => Promise<string | null>
  onClose: () => void
  returnFocus: () => void
}) {
  const id = useId()
  const [to, setTo] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()
  const go = async () => {
    setBusy(true)
    setError(undefined)
    const refused = await onMove(to)
    setBusy(false)
    if (refused === null) onClose()
    else setError(refused)
  }
  return (
    <Confirm title={`Remove ${name}?`} testId="move-issues" action="Move and remove" busy={busy} busyLabel="Moving…" error={error}
      unavailable={to ? undefined : `Choose the new ${noun} first.`} returnFocus={returnFocus} onCancel={onClose} onConfirm={() => void go()}
      fields={(
        <>
          <label className={field.fieldLabel} htmlFor={id}>Move {issues === 1 ? 'it' : 'them'} to</label>
          <Select id={id} value={to} onChange={setTo} placeholder="Choose one" options={targets} busy={busy} />
        </>
      )}>
      {inWords(noun, issues, trashed)}
    </Confirm>
  )
}
