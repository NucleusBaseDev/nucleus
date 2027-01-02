import { useState } from 'react'
import { Button } from '../../ui/Button'
import { useUnsaved } from './unsaved'
import field from '../../ui/field.module.css'
import styles from './LevelScreen.module.css'

/** A whole number of megabytes (the upload limit), saved with Save. */
export function MegabytesEditor({
  value,
  busy,
  labelledBy,
  describedBy,
  testId,
  onSave,
}: {
  value: number
  busy: boolean
  labelledBy: string
  describedBy: string
  testId: string
  onSave: (v: number) => Promise<void>
}) {
  const [draft, setDraft] = useState(String(value))
  const n = Number(draft)
  const dirty = draft.trim() !== String(value)
  useUnsaved(dirty)
  const valid = /^\d+$/.test(draft.trim()) && n >= 1 && n <= 1024
  return (
    <div role="group" aria-labelledby={labelledBy}>
      <label className={styles.megabytesRow}>
        <input
          className={`${field.fieldInput} ${styles.megabytesInput}`}
          type="number"
          inputMode="numeric"
          min={1}
          max={1024}
          step={1}
          value={draft}
          aria-labelledby={labelledBy}
          aria-describedby={describedBy}
          aria-invalid={!valid || undefined}
          data-testid={testId}
          onChange={(e) => setDraft(e.target.value)}
        />
        <span className={styles.megabytesUnit}>MB</span>
      </label>
      {!valid && <p className={field.fieldError}>Enter a whole number from 1 to 1024.</p>}
      <SaveBar dirty={dirty} busy={busy} onReset={() => setDraft(String(value))} onSave={() => valid && void onSave(n)} />
    </div>
  )
}

function SaveBar({ dirty, busy, onSave, onReset }: { dirty: boolean; busy: boolean; onSave: () => void; onReset: () => void }) {
  if (!dirty) return null
  return (
    <div className={styles.saveBar}>
      <Button size="small" onClick={onReset}>
        Discard
      </Button>
      <Button kind="main" busy={busy} busyLabel="Saving…" onClick={onSave} data-testid="template-save">
        Save
      </Button>
    </div>
  )
}
